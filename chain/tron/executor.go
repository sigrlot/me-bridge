package tron

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/errors"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	sign "github.com/st-chain/me-bridge/signer"
)

var feeLimits = map[string]int64{
	"updateRelayerSet": 10000000,
	"submitBatch":      20000000,
}

// TransactionExecutor 实现 relayer.Executor 接口，执行 Tron 链上的跨链交易
type TransactionExecutor struct {
	client *Client
	status *relayer.ExecutorStatus
	errCh  chan error
	logger *log.Logger

	signer     sign.TronSigner
	minBalance *big.Int
	feeCalc    relayer.FeeCalculator
	txTracker  *chain.TxTracker // 交易跟踪器

	ctx    context.Context
	cancel context.CancelFunc
}

// NewTransactionExecutor 创建新的 Tron 交易执行器
func NewTransactionExecutor(
	client *Client,
	signer sign.TronSigner,
	minBalance *big.Int,
	feeCalc relayer.FeeCalculator,
	txTracker *chain.TxTracker,
) *TransactionExecutor {
	return &TransactionExecutor{
		client:     client,
		signer:     signer,
		minBalance: minBalance,
		feeCalc:    feeCalc,
		txTracker:  txTracker,
		logger:     log.WithComponent("tron-executor"),
	}
}

// Init 初始化执行器
func (e *TransactionExecutor) Init(errCh chan error) error {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.status = &relayer.ExecutorStatus{
		Name:    e.client.Name() + "-executor",
		Address: e.signer.TronAddress().String(),
	}
	e.errCh = errCh

	// 检查账户余额
	balance, err := e.client.GetBalance(e.signer.TronAddress())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}
	if e.minBalance != nil && e.minBalance.Cmp(big.NewInt(0)) > 0 && balance.Cmp(e.minBalance) < 0 {
		return fmt.Errorf("insufficient balance: have %s, need at least %s", balance.String(), e.minBalance.String())
	}
	e.logger.Info("Executor Tron balance check", map[string]any{
		"address": e.signer.TronAddress().String(),
		"balance": balance.String(),
	})

	// 启动交易跟踪器
	e.txTracker.Start(errCh)

	e.logger.Info("Tron TransactionExecutor started", map[string]any{
		"address": e.signer.TronAddress().String(),
	})

	return nil
}

// Close 关闭执行器
func (e *TransactionExecutor) Close() error {
	e.logger.Debug("Tron TransactionExecutor closing")
	if e.cancel != nil {
		e.cancel()
	}

	// 停止交易跟踪器
	if e.txTracker != nil {
		e.txTracker.Stop()
	}

	e.logger.Info("Tron TransactionExecutor closed")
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

// executeRelaySetUpdateMsg 执行中继器集合更新消息
func (e *TransactionExecutor) executeRelaySetUpdateMsg(ctx context.Context, msg relayer.RelaySetUpdateMsg) error {
	e.logger.Debug("Executing relay set update message", map[string]any{
		"nonce":        msg.NewRelayerNonce,
		"relayerCount": len(msg.NewRelayers),
	})

	contract := e.client.contract

	// 获取方法的ABI
	method, ok := contract.ABI.Methods["updateRelayerSet"]
	if !ok {
		return fmt.Errorf("contract ABI does not contain method: updateRelayerSet")
	}

	// 将 string 地址转换为 common.Address
	newRelayers := make([]common.Address, len(msg.NewRelayers))
	for i, addr := range msg.NewRelayers {
		newRelayers[i] = common.HexToAddress(addr)
	}

	currentRelayers := make([]common.Address, len(msg.CurrentRelayers))
	for i, addr := range msg.CurrentRelayers {
		currentRelayers[i] = common.HexToAddress(addr)
	}

	// 转换 uint64 切片为 *big.Int 切片
	newPowers := make([]*big.Int, len(msg.NewPowers))
	for i, p := range msg.NewPowers {
		newPowers[i] = new(big.Int).SetUint64(p)
	}

	currentPowers := make([]*big.Int, len(msg.CurrentPowers))
	for i, p := range msg.CurrentPowers {
		currentPowers[i] = new(big.Int).SetUint64(p)
	}

	// 编码参数
	data, err := method.Inputs.Pack(
		newRelayers,
		newPowers,
		msg.NewRelayerNonce,
		currentRelayers,
		currentPowers,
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

	// 构建交易
	txExt, err := e.client.BuildTx(e.signer.TronAddress(), append(method.ID, data...))
	if err != nil {
		if strings.Contains(err.Error(), errors.ErrNewRelayerSetNonceMustBeGreater) {
			// 已经中继过该消息，跳过执行
			e.logger.Warn("Relayer set is already exists, skipping execute RelaySetUpdateMsg", map[string]any{
				"newRelayerNonce": msg.NewRelayerNonce,
			})
			return nil
		}
		return fmt.Errorf("failed to build transaction: %w", err)
	}

	// 发送交易
	txId, err := e.client.SendTx(txExt, e.signer)
	if err != nil {
		return fmt.Errorf("failed to send transaction: %w", err)
	}

	// 跟踪交易
	e.txTracker.Track(txId, e.signer.TronAddress().String(), 0)

	return nil
}

// executeOutgoingBatchMsg 执行批量跨出消息
func (e *TransactionExecutor) executeOutgoingBatchMsg(ctx context.Context, msg relayer.OutgoingBatchMsg) error {
	e.logger.Debug("Executing outgoing batch message", map[string]any{
		"relayNonce":   msg.CompositeNonce[0],
		"batchNonce":   msg.CompositeNonce[1],
		"relayerCount": len(msg.Relayers),
		"txCount":      len(msg.Receivers),
	})

	contract := e.client.contract

	// 获取方法的ABI
	method, ok := contract.ABI.Methods["submitBatch"]
	if !ok {
		return fmt.Errorf("contract ABI does not contain method: submitBatch")
	}

	// 将 string 地址转换为 common.Address
	relayers := make([]common.Address, len(msg.Relayers))
	for i, addr := range msg.Relayers {
		relayers[i] = common.HexToAddress(addr)
	}

	receivers := make([]common.Address, len(msg.Receivers))
	for i, addr := range msg.Receivers {
		receivers[i] = common.HexToAddress(addr)
	}

	// 转换 uint64 切片为 *big.Int 切片
	powers := make([]*big.Int, len(msg.Powers))
	for i, p := range msg.Powers {
		powers[i] = new(big.Int).SetUint64(p)
	}

	amounts := make([]*big.Int, len(msg.Amounts))
	for i, a := range msg.Amounts {
		amounts[i] = new(big.Int).SetUint64(a)
	}

	fees := make([]*big.Int, len(msg.Fees))
	for i, f := range msg.Fees {
		fees[i] = new(big.Int).SetUint64(f)
	}

	// 转换 composite nonce 为 *big.Int 切片
	compositeNonce := [2]*big.Int{
		new(big.Int).SetUint64(msg.CompositeNonce[0]),
		new(big.Int).SetUint64(msg.CompositeNonce[1]),
	}

	// 编码参数
	data, err := method.Inputs.Pack(
		relayers,
		powers,
		msg.Vs,
		msg.Rs,
		msg.Ss,
		amounts,
		receivers,
		fees,
		compositeNonce,
		common.HexToAddress(msg.RawEvent.TokenContract),
		new(big.Int).SetUint64(msg.BatchTimeout),
		e.signer.TronAddress(), // feeReceiver
	)
	if err != nil {
		return fmt.Errorf("failed to pack submitBatch params: %w", err)
	}

	e.logger.Debug("Encoded submitBatch data", map[string]any{
		"data": fmt.Sprintf("%x", data),
	})

	// 构建交易
	txExt, err := e.client.BuildTx(e.signer.TronAddress(), append(method.ID, data...))
	if err != nil {
		// 已经中继过该消息，跳过执行
		if strings.Contains(err.Error(), errors.ErrNewBatchNonceMustBeGreater) {
			e.logger.Warn("Batch is already exists, skipping execute OutgoingBatchMsg", map[string]any{
				"batchNonce": msg.CompositeNonce[1],
			})
			return nil
		}
		// 批次已经超时，跳过执行
		if strings.Contains(err.Error(), errors.ErrBatchTimeoutMustBeGreater) {
			e.logger.Warn("Batch is already timeout, skipping execute OutgoingBatchMsg", map[string]any{
				"batchNonce": msg.CompositeNonce[1],
				"timeout":    msg.BatchTimeout,
			})
			return nil
		}

		return fmt.Errorf("failed to build transaction: %w", err)
	}

	// 发送交易
	_, err = e.client.SendTx(txExt, e.signer)
	if err != nil {
		return fmt.Errorf("failed to send transaction: %w", err)
	}

	return nil
}
