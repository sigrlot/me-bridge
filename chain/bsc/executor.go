package bsc

import (
	"context"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	sign "github.com/st-chain/me-bridge/signer"
)

// gasLimits 定义了不同交易类型的默认 Gas 限制
var gasLimits = map[string]uint64{
	"updateRelayerSet": 100000,
	"submitBatch":      200000,
}

// TransactionExecutor 实现 relayer.Executor 接口，执行 BSC 链上的跨链交易
type TransactionExecutor struct {
	client *Client
	status *relayer.ExecutorStatus
	errCh  chan error
	logger *log.Logger

	signer     sign.ETHSigner
	minBalance *big.Int // 最小BSC余额预留
	feeCalc    relayer.FeeCalculator
	txTracker  *chain.TxTracker // 交易跟踪器

	ctx    context.Context
	cancel context.CancelFunc
}

// NewTransactionExecutor 创建新的 BSC 交易执行器
func NewTransactionExecutor(
	client *Client,
	signer sign.ETHSigner,
	minBalance *big.Int,
	feeCalc relayer.FeeCalculator,
	txTracker *chain.TxTracker,
) *TransactionExecutor {
	ctx, cancel := context.WithCancel(context.Background())

	return &TransactionExecutor{
		client:     client,
		signer:     signer,
		minBalance: minBalance,
		feeCalc:    feeCalc,
		txTracker:  txTracker,
		logger:     log.WithComponent("bsc-executor"),

		ctx:    ctx,
		cancel: cancel,
	}
}

// Init 初始化执行器
func (e *TransactionExecutor) Init(errCh chan error) error {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.errCh = errCh

	// 检查签名器余额
	balance, err := e.client.GetBalance(e.signer.EthAddress().Hex())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}
	if e.minBalance != nil && e.minBalance.Cmp(big.NewInt(0)) > 0 && balance.Cmp(e.minBalance) < 0 {
		return fmt.Errorf("insufficient balance: have %s, need at least %s", balance.String(), e.minBalance.String())
	}
	e.logger.Info("Executor BSC balance check", map[string]any{
		"address": e.signer.EthAddress().Hex(),
		"balance": balance.String(),
	})

	// 初始化签名器nonce
	nonce, err := e.client.GetNonce(e.signer.EthAddress().Hex())
	if err != nil {
		return fmt.Errorf("failed to get nonce: %w", err)
	}
	e.status.Nonce.Store(nonce)

	// 启动交易跟踪器
	e.txTracker.Start(errCh)

	e.logger.Info("BSC TransactionExecutor started", map[string]any{
		"address": e.signer.EthAddress().Hex(),
		"nonce":   nonce,
	})

	return nil
}

// Close 关闭执行器
func (e *TransactionExecutor) Close() error {
	if e.cancel != nil {
		e.cancel()
	}

	// 停止交易跟踪器
	if e.txTracker != nil {
		e.txTracker.Stop()
	}

	e.logger.Info("BSC TransactionExecutor closed")
	return nil
}

// Status 返回执行器状态
func (e *TransactionExecutor) Status() relayer.ExecutorStatus {
	return *e.status
}

// Execute 执行单个消息
func (e *TransactionExecutor) Execute(msg relayer.Message) error {
	ctx, cancel := context.WithTimeout(e.ctx, e.client.timeout)
	defer cancel()

	switch m := msg.(type) {
	case relayer.RelaySetUpdateMsg:
		return e.executeRelaySetUpdateMsg(ctx, m)
	case relayer.OutgoingBatchMsg:
		return e.executeOutgoingBatchMsg(ctx, m)
	default:
		return fmt.Errorf("unsupported message type: %T", msg)
	}
}

// buildTx 构建交易
func (e *TransactionExecutor) buildTx(ctx context.Context, to common.Address, data []byte) (*types.Transaction, error) {
	// 预估gas
	// TODO: 增加配置项，决定是否预估
	gasLimit, err := e.client.EstimateGas(to, data)
	if err != nil {
		return nil, fmt.Errorf("failed to estimate gas: %w", err)
	}

	return types.NewTx(&types.LegacyTx{
		Nonce:    e.status.Nonce.Load(),
		GasPrice: new(big.Int).SetUint64(e.client.GasPrice()),
		Gas:      uint64(float64(gasLimit) * 1.2),
		To:       &to,
		Data:     data,
	}), nil
}

// sendTx 发送交易
func (e *TransactionExecutor) sendTx(ctx context.Context, tx *types.Transaction) error {
	signedTx, err := e.signer.SignEthTx(ctx, tx, e.client.chainID)
	if err != nil {
		return fmt.Errorf("failed to sign transaction: %w", err)
	}

	err = e.client.client.SendTransaction(ctx, signedTx)
	if err != nil {
		return fmt.Errorf("failed to send transaction: %w", err)
	}

	// 成功发送交易
	e.status.Nonce.Add(1)

	// 跟踪交易
	e.txTracker.Track(signedTx.Hash().Hex(), e.signer.EthAddress().Hex(), tx.Nonce())

	e.logger.Info("Transaction sent", map[string]any{
		"txHash":   signedTx.Hash().Hex(),
		"nonce":    tx.Nonce(),
		"gasPrice": tx.GasPrice(),
	})

	return nil
}

func (e *TransactionExecutor) executeRelaySetUpdateMsg(ctx context.Context, msg relayer.RelaySetUpdateMsg) error {
	e.logger.Debug("Executing confirm relay set message", map[string]any{
		"chain":      msg.RawEvent.Network,
		"relayNonce": msg.NewRelayerNonce,
	})

	// 获取方法的ABI
	method, ok := e.client.contract.ABI.Methods["updateRelayerSet"]
	if !ok {
		return fmt.Errorf("contract ABI does not contain method: updateRelayerSet")
	}

	// 编码参数
	// TODO: 检查参数编码合法性
	data, err := method.Inputs.Pack(
		msg.NewRelayers,
		msg.NewPowers,
		msg.NewRelayerNonce,
		msg.CurrentRelayers,
		msg.CurrentPowers,
		msg.CurrentRelayerNonce,
		msg.Vs,
		msg.Rs,
		msg.Ss,
	)
	if err != nil {
		return fmt.Errorf("failed to pack updateRelayerSet params: %w", err)
	}

	e.logger.Debug("Encoded updateRelayerSet data", map[string]any{
		"data": fmt.Sprintf("%x", data),
	})

	// 构建并发送交易
	tx, err := e.buildTx(ctx, common.HexToAddress(e.client.contract.Address), append(method.ID, data...))
	if err != nil {
		return fmt.Errorf("failed to build tx: %w", err)
	}

	if err := e.sendTx(ctx, tx); err != nil {
		return fmt.Errorf("failed to send tx: %w", err)
	}

	return nil
}

// executeBatchOut 执行批量跨出消息
func (e *TransactionExecutor) executeOutgoingBatchMsg(ctx context.Context, msg relayer.OutgoingBatchMsg) error {
	e.logger.Debug("Executing batch out message", map[string]any{
		"relayNonce":   msg.CompositeNonce[0],
		"batchNonce":   msg.CompositeNonce[1],
		"relayerCount": len(msg.Relayers),
		"txCount":      len(msg.Receivers),
	})

	// 获取方法的ABI
	method, ok := e.client.contract.ABI.Methods["submitBatch"]
	if !ok {
		return fmt.Errorf("contract ABI does not contain method: submitBatch")
	}

	// 编码参数
	// TODO: 检查参数编码合法性
	data, err := method.Inputs.Pack(
		msg.Relayers,
		msg.Powers,
		msg.Vs,
		msg.Rs,
		msg.Ss,
		msg.Amounts,
		msg.Receivers,
		msg.Fees,
		msg.CompositeNonce,
		msg.RawEvent.TokenContract,
		msg.BatchTimeout,
		e.signer.EthAddress().Hex(),
	)
	if err != nil {
		return fmt.Errorf("failed to pack updateRelayerSet params: %w", err)
	}

	e.logger.Debug("Encoded updateRelayerSet data", map[string]any{
		"data": fmt.Sprintf("%x", data),
	})

	// 构建并发送交易
	tx, err := e.buildTx(ctx, common.HexToAddress(e.client.contract.Address), append(method.ID, data...))
	if err != nil {
		return fmt.Errorf("failed to build tx: %w", err)
	}

	if err := e.sendTx(ctx, tx); err != nil {
		return fmt.Errorf("failed to send tx: %w", err)
	}

	return nil
}
