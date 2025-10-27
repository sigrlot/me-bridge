package meta

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	sign "github.com/st-chain/me-bridge/signer"
	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// gasLimits 定义了不同交易类型的默认 Gas 限制
var gasLimits = map[string]uint64{
	"transfer": 21000,
	"BatchOut": 60000,
}

// TransactionExecutor 实现 relay.Executor 接口，执行 Meta 链上的跨链交易
type TransactionExecutor struct {
	client *Client
	errCh  chan error
	logger *log.Logger

	signer     sign.CosmosSigner
	accNumber  uint64
	sequence   atomic.Uint64
	minBalance *big.Int // 最小余额

	maxGasPrice *big.Int
	gasLimit    uint64
	feeLimit    cosmostypes.Coins
	feeCalc     relay.FeeCalculator
	txTracker   *chain.TxTracker // 交易跟踪器

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// 执行统计
	executedCount atomic.Uint64
	failedCount   atomic.Uint64
}

// NewTransactionExecutor 创建新的 ME 交易执行器
func NewTransactionExecutor(
	client *Client,
	signer sign.CosmosSigner,
	minBalance *big.Int,
	maxGasPrice *big.Int,
	feeCalc relay.FeeCalculator,
	txTracker *chain.TxTracker,
) *TransactionExecutor {
	return &TransactionExecutor{
		client:      client,
		signer:      signer,
		minBalance:  minBalance,
		maxGasPrice: maxGasPrice,
		feeCalc:     feeCalc,
		txTracker:   txTracker,
		logger:      log.WithComponent("bsc-executor"),
	}
}

// Init 初始化执行器
func (e *TransactionExecutor) Init(errCh chan error) error {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.errCh = errCh

	// 检查签名器余额
	balance, err := e.client.GetBalance(e.signer.CosmosAddress().String())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}
	if balance.Cmp(e.minBalance) < 0 {
		return fmt.Errorf("insufficient balance: have %s, need at least %s", balance.String(), e.minBalance.String())
	}
	e.logger.Info("Executor BSC balance check", map[string]any{
		"address": e.signer.CosmosAddress().String(),
		"balance": balance.String(),
	})

	// 初始化签名器nonce
	accInfo, err := e.client.GetAccountInfo(e.signer.CosmosAddress().String())
	if err != nil {
		return fmt.Errorf("failed to get nonce: %w", err)
	}
	e.sequence.Store(accInfo.GetSequence())

	// 启动交易跟踪器
	e.txTracker.Start(errCh)

	e.logger.Info("BSC TransactionExecutor started", map[string]any{
		"address": e.signer.CosmosAddress().String(),
		"nonce":   accInfo.GetSequence(),
	})

	return nil
}

// Execute 执行单个消息
func (e *TransactionExecutor) Execute(ctx context.Context, msg relay.Message) error {
	switch m := msg.(type) {
	case relay.SendInMsg:
		return e.executeInMsg(ctx, m)
	default:
		return fmt.Errorf("unsupported message type: %T", msg)
	}
}

// Stop 停止执行器
func (e *TransactionExecutor) Stop() error {
	if e.cancel != nil {
		e.cancel()
	}

	// 停止交易跟踪器
	if e.txTracker != nil {
		e.txTracker.Stop()
	}

	e.wg.Wait()

	e.logger.Info("BSC TransactionExecutor stopped", map[string]any{
		"executedCount": e.executedCount.Load(),
		"failedCount":   e.failedCount.Load(),
	})
	return nil
}

// Status 返回执行器状态
func (e *TransactionExecutor) Status() (*relay.ExecutorStatus, error) {
	// 获取账户余额
	balance, err := e.client.GetBalance(e.signer.CosmosAddress().String())
	if err != nil {
		return &relay.ExecutorStatus{
			ChainID:   e.client.chainID,
			Nonce:     e.sequence.Load(),
			Balance:   big.NewInt(0),
			IsRunning: false,
			Error:     err,
		}, err
	}

	return &relay.ExecutorStatus{
		ChainID:   e.client.chainID,
		Nonce:     e.sequence.Load(),
		Balance:   balance,
		IsRunning: true,
		Error:     nil,
	}, nil
}

func (e *TransactionExecutor) SendTx(ctx context.Context, msg cosmostypes.Msg) (any, error) {
	// 创建 TxBuilder
	txConfig := authtx.NewTxConfig(nil, authtx.DefaultSignModes)
	txBuilder := txConfig.NewTxBuilder()

	// 设置消息
	if err := txBuilder.SetMsgs(msg); err != nil {
		return nil, fmt.Errorf("keysigner: failed to set message: %w", err)
	}

	// 设置手续费
	txBuilder.SetFeeAmount(e.feeLimit)
	txBuilder.SetGasLimit(e.gasLimit)

	// 获取签名者地址
	signerAddr := e.signer.CosmosAddress()

	// 设置签名模式
	signMode := txConfig.SignModeHandler().DefaultMode()

	// 准备签名数据
	signerData := authsigning.SignerData{
		ChainID:       e.client.chainID,
		AccountNumber: e.accNumber,
		Sequence:      e.sequence.Load(),
	}

	// 获取要签名的字节
	bytesToSign, err := txConfig.SignModeHandler().GetSignBytes(signMode, signerData, txBuilder.GetTx())
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to get sign bytes: %w", err)
	}

	// 对数据进行签名
	signature, err := e.signer.SignData(ctx, bytesToSign, false)
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign cosmos tx: %w", err)
	}

	// 构建签名数据
	sigData := &signing.SingleSignatureData{
		SignMode:  signMode,
		Signature: signature,
	}

	sig := signing.SignatureV2{
		PubKey:   e.getCosmosPubKey(),
		Data:     sigData,
		Sequence: config.Sequence,
	}

	// 设置签名
	if err := txBuilder.SetSignatures(sig); err != nil {
		return nil, fmt.Errorf("keysigner: failed to set signatures: %w", err)
	}

	// 编码交易
	txBytes, err := txConfig.TxEncoder()(txBuilder.GetTx())
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to encode tx: %w", err)
	}

	return txBytes, nil
}

// executeSendInMsg 执行跨入消息
func (e *TransactionExecutor) executeSendInMsg(ctx context.Context, msg relay.SendInMsg) error {
	e.logger.Debug("Executing batch out message", map[string]any{
		"token":    msg.TokenContract,
		"sender":   msg.Sender,
		"receiver": msg.Receiver,
		"amount":   msg.Amount,
		"nonce":    msg.EventNonce,
	})

	amount, ok := cosmostypes.NewIntFromString(msg.Amount)
	if !ok {
		return fmt.Errorf("invalid amount: %s", msg.Amount)
	}

	query := gravitypes.MsgSendToMeClaim{
		EventNonce:     msg.EventNonce,
		BlockHeight:    msg.BlockHeight,
		TokenContract:  msg.TokenContract,
		Amount:         amount,
		Sender:         msg.Sender,
		Receiver:       msg.Receiver,
		RelayerAddress: e.signer.CosmosAddress().String(),
		ChainName:      "", // TODO: 修复
	}

	resp, err := e.client.gravityServer.SendToMeClaim(ctx, &query)

	// 获取当前 nonce 和 gas price
	nonce := e.sequence.Load()
	gasPrice := e.client.GasPrice()
	if e.maxGasPrice != nil && gasPrice.Cmp(e.maxGasPrice) > 0 {
		gasPrice = e.maxGasPrice
	}

	if err != nil {
		e.failedCount.Add(1)
		e.logger.Error("Failed to submit batch transaction", map[string]any{
			"error": err,
			"nonce": nonce,
		})
		return fmt.Errorf("failed to submit batch transaction: %w", err)
	}

	// 成功发送交易
	e.sequence.Add(1)
	e.executedCount.Add(1)

	// 跟踪交易
	e.txTracker.Track(tx.Hash().Hex(), e.signer.EthAddress().Hex(), nonce)

	e.logger.Info("SubmitBatch transaction sent", map[string]any{
		"txHash":   tx.Hash().Hex(),
		"nonce":    nonce,
		"gasPrice": gasPrice,
	})

	return nil
}
