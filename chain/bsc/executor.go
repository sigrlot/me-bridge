package bsc

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/st-chain/me-bridge-contract/abigen/eth"
	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	"github.com/st-chain/me-bridge/signer"
)

// gasLimits 定义了不同交易类型的默认 Gas 限制
var gasLimits = map[string]uint64{
	"updateRelayerSet": 100000,
	"submitBatch":      200000,
}

// TransactionExecutor 实现 relayer.Executor 接口，执行 BSC 链上的跨链交易
type TransactionExecutor struct {
	client       *Client
	contract     *eth.BridgeLogicETH
	contractAddr string
	contractABI  abi.ABI
	errCh        chan error
	logger       *log.Logger

	signer     signer.ETHSigner
	nonce      atomic.Uint64
	minBalance *big.Int // 最小BSC余额预留

	maxGasPrice *big.Int
	feeCalc     relayer.FeeCalculator
	txTracker   *chain.TxTracker // 交易跟踪器

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// 执行统计
	executedCount atomic.Uint64
	failedCount   atomic.Uint64
}

// NewTransactionExecutor 创建新的 BSC 交易执行器
func NewTransactionExecutor(
	client *Client,
	contractAddr string,
	signer signer.ETHSigner,
	minBalance *big.Int,
	maxGasPrice *big.Int,
	feeCalc relayer.FeeCalculator,
	txTracker *chain.TxTracker,
) *TransactionExecutor {
	return &TransactionExecutor{
		client:       client,
		contractAddr: contractAddr,
		signer:       signer,
		minBalance:   minBalance,
		maxGasPrice:  maxGasPrice,
		feeCalc:      feeCalc,
		txTracker:    txTracker,
		logger:       log.WithComponent("bsc-executor"),
	}
}

// Init 初始化执行器
func (e *TransactionExecutor) Init(errCh chan error) error {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.errCh = errCh

	contract, err := eth.NewBridgeLogicETH(common.HexToAddress(e.contractAddr), e.client.client)
	if err != nil {
		return err
	}
	e.contract = contract

	contractABI, err := eth.BridgeLogicETHMetaData.GetAbi()
	if err != nil {
		return fmt.Errorf("failed to get contract ABI: %w", err)
	}
	e.contractABI = *contractABI

	// 检查签名器余额
	balance, err := e.client.GetBalance(e.signer.EthAddress().Hex())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}
	if balance.Cmp(e.minBalance) < 0 {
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
	e.nonce.Store(nonce)

	// 启动交易跟踪器
	e.txTracker.Start(errCh)

	e.logger.Info("BSC TransactionExecutor started", map[string]any{
		"address": e.signer.EthAddress().Hex(),
		"nonce":   nonce,
	})

	return nil
}

// Execute 执行单个消息
func (e *TransactionExecutor) Execute(ctx context.Context, msg relayer.Message) error {
	switch m := msg.(type) {
	case relayer.RelaySetUpdateMsg:
		return e.executeRelaySetUpdateMsg(ctx, m)
	case relayer.OutgoingBatchMsg:
		return e.executeOutgoingBatchMsg(ctx, m)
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
func (e *TransactionExecutor) Status() (*relayer.ExecutorStatus, error) {
	// 获取账户余额
	balance, err := e.client.GetBalance(e.signer.EthAddress().Hex())
	if err != nil {
		return &relayer.ExecutorStatus{
			Nonce:     e.nonce.Load(),
			Balance:   big.NewInt(0),
			IsRunning: false,
		}, err
	}

	return &relayer.ExecutorStatus{
		Nonce:     e.nonce.Load(),
		Balance:   balance,
		IsRunning: true,
	}, nil
}

// buildTx 构建交易
func (e *TransactionExecutor) buildTx(ctx context.Context, to common.Address, data []byte) (*types.Transaction, error) {
	// 获取当前 nonce 和 gas price
	nonce := e.nonce.Load()
	gasPrice := e.client.GasPrice()
	if e.maxGasPrice != nil && gasPrice.Cmp(e.maxGasPrice) > 0 {
		gasPrice = e.maxGasPrice
	}

	// 构建交易
	tx := types.NewTransaction(nonce, to, big.NewInt(0), gasLimits[""], gasPrice, data)
	return tx, nil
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
	e.nonce.Add(1)
	e.executedCount.Add(1)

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
		"chain":      msg.RawData.ChainName,
		"relayNonce": msg.NewRelayerNonce,
	})

	// 获取方法的ABI
	method, ok := e.contractABI.Methods["updateRelayerSet"]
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
	tx, err := e.buildTx(ctx, common.HexToAddress(e.contractAddr), append(method.ID, data...))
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
	method, ok := e.contractABI.Methods["submitBatch"]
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
		msg.RawData.TokenContract,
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
	tx, err := e.buildTx(ctx, common.HexToAddress(e.contractAddr), append(method.ID, data...))
	if err != nil {
		return fmt.Errorf("failed to build tx: %w", err)
	}

	if err := e.sendTx(ctx, tx); err != nil {
		return fmt.Errorf("failed to send tx: %w", err)
	}

	return nil
}
