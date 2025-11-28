package bsc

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
	"github.com/st-chain/me-bridge/utils"
	"github.com/st-chain/me-bridge/utils/address"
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
		logger:     log.WithComponent(fmt.Sprintf("bsc-executor(%s)", client.Name())),

		ctx:    ctx,
		cancel: cancel,
	}
}

// Init 初始化执行器
func (e *TransactionExecutor) Init(errCh chan error) error {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.status = &relayer.ExecutorStatus{
		Name:    e.client.Name() + "-executor",
		Address: e.signer.EthAddress().String(),
	}
	e.errCh = errCh

	// 检查签名器余额
	balance, err := e.client.GetBalance(e.signer.EthAddress().Hex())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}
	if e.minBalance != nil && e.minBalance.Cmp(big.NewInt(0)) > 0 && balance.Cmp(e.minBalance) < 0 {
		return fmt.Errorf("insufficient balance from address %s: have %s, need at least %s", e.signer.EthAddress().Hex(), balance.String(), e.minBalance.String())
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
	e.logger.Debug("BSC TransactionExecutor closing")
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

	var err error
	switch m := msg.(type) {
	case *relayer.RelaySetUpdateMsg:
		err = e.executeRelaySetUpdateMsg(ctx, m)
	case *relayer.OutgoingBatchMsg:
		err = e.executeOutgoingBatchMsg(ctx, m)
	default:
		err = fmt.Errorf("unsupported message type: %T", msg)
	}

	// 处理非业务层面导致的交易错误
	return e.client.HandleTxError(err)
}

func (e *TransactionExecutor) executeRelaySetUpdateMsg(ctx context.Context, msg *relayer.RelaySetUpdateMsg) error {
	e.logger.Debug("Executing confirm relay set message", map[string]any{
		"chain":      msg.RawEvent.Network,
		"relayNonce": msg.NewRelayerNonce,
	})

	// 获取ABI
	method, ok := e.client.contract.ABI.Methods["updateRelayerSet"]
	if !ok {
		return fmt.Errorf("contract ABI does not contain method: updateRelayerSet")
	}

	// 编码参数
	data, err := method.Inputs.Pack(
		address.SliceHexToEthAddress(msg.NewRelayers),
		utils.SliceUint64ToBigInt(msg.NewPowers),
		new(big.Int).SetUint64(msg.NewRelayerNonce),
		address.SliceHexToEthAddress(msg.CurrentRelayers),
		utils.SliceUint64ToBigInt(msg.CurrentPowers),
		new(big.Int).SetUint64(msg.CurrentRelayerNonce),
		msg.Vs,
		msg.Rs,
		msg.Ss,
	)
	if err != nil {
		return fmt.Errorf("failed to pack updateRelayerSet params: %w", err)
	}

	// 构建交易（预执行）
	tx, err := e.client.BuildTx(
		e.signer.EthAddress(),
		common.HexToAddress(e.client.contract.Address),
		e.status.Nonce.Load(),
		append(method.ID, data...),
	)
	if err != nil {
		// if strings.Contains(err.Error(), errors.ErrNewRelayerSetNonceMustBeGreater) {
		// 	// 已经中继过该消息，跳过执行
		// 	e.logger.Warn("Relayer set is already exists, skipping execute RelaySetUpdateMsg", map[string]any{
		// 		"newRelayerNonce": msg.NewRelayerNonce,
		// 	})
		// 	return nil
		// }

		// 预执行结果无法精确判断是否已经中继过该消息，只能在执行前查询relayerNonce判断
		relayerSNonce, err := e.client.GetLastRelayerSetNonce()
		if err != nil {
			return fmt.Errorf("failed to get last relayer set nonce: %w", err)
		}
		if relayerSNonce.Uint64() >= msg.NewRelayerNonce {
			// 已经中继过该消息，跳过执行
			e.logger.Warn("Relayer set is already exists, skipping execute RelaySetUpdateMsg", map[string]any{
				"newRelayerNonce": msg.NewRelayerNonce,
			})
			return nil
		}

		return fmt.Errorf("failed to build tx: %w", err)
	}

	// 发送交易
	if err := e.client.SendTx(tx, e.signer); err != nil {
		return fmt.Errorf("failed to send tx: %w", err)
	}
	e.status.Nonce.Add(1)
	e.txTracker.Track(tx.Hash().Hex(), e.signer.EthAddress().Hex(), tx.Nonce())

	// 记录日志
	e.logger.Info("RelaySetUpdateMsg executed", map[string]any{
		"txHash":          tx.Hash().Hex(),
		"newRelayerNonce": msg.NewRelayerNonce,
	})

	return nil
}

// executeBatchOut 执行批量跨出消息
func (e *TransactionExecutor) executeOutgoingBatchMsg(ctx context.Context, msg *relayer.OutgoingBatchMsg) error {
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
	compositeNonce := [2]*big.Int{
		new(big.Int).SetUint64(msg.CompositeNonce[0]),
		new(big.Int).SetUint64(msg.CompositeNonce[1]),
	}

	data, err := method.Inputs.Pack(
		address.SliceHexToEthAddress(msg.Relayers),
		utils.SliceUint64ToBigInt(msg.Powers),
		msg.Vs,
		msg.Rs,
		msg.Ss,
		utils.SliceStringToBigInt(msg.Amounts),
		address.SliceHexToEthAddress(msg.Receivers),
		utils.SliceStringToBigInt(msg.Fees),
		compositeNonce,
		common.HexToAddress(msg.RawEvent.TokenContract),
		new(big.Int).SetUint64(msg.BatchTimeout),
		e.signer.EthAddress(),
	)
	if err != nil {
		return fmt.Errorf("failed to pack submitBatch params: %w", err)
	}

	// 构建交易（预执行）
	tx, err := e.client.BuildTx(
		e.signer.EthAddress(),
		common.HexToAddress(e.client.contract.Address),
		e.status.Nonce.Load(),
		append(method.ID, data...),
	)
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
		// 存在缺漏的消息（通常为链上交易失败引起），需要删除本地块高缓存，从链上状态恢复
		// TODO: 目前交易会执行成功（无法通过错误感知该情况），且已经中继过该消息（缺漏是因为交易执行失败导致），忽略该情况处理

		return fmt.Errorf("failed to build tx: %w", err)
	}

	// 发送交易
	if err := e.client.SendTx(tx, e.signer); err != nil {
		return fmt.Errorf("failed to send tx: %w", err)
	}
	e.status.Nonce.Add(1)
	e.txTracker.Track(tx.Hash().Hex(), e.signer.EthAddress().Hex(), tx.Nonce())

	// 记录日志
	e.logger.Info("OutgoingBatchMsg executed", map[string]any{
		"txHash":     tx.Hash().Hex(),
		"batchNonce": msg.CompositeNonce[1],
	})

	return nil
}
