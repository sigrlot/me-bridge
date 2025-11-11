package tron

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/api"

	"github.com/st-chain/me-bridge/chain"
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

// buildTx 构建未签名的交易（使用 ABI 编码）
func (e *TransactionExecutor) buildTx(ctx context.Context, methodName string, data []byte) (*api.TransactionExtention, error) {
	// 解析合约地址
	contractAddr, err := address.Base58ToAddress(e.client.contract.Address)
	if err != nil {
		return nil, fmt.Errorf("failed to decode contract address: %w", err)
	}

	// 预执行交易
	constantResult, err := e.client.TriggerConstantContract(e.signer.TronAddress(), contractAddr, data)
	if err != nil {
		return nil, fmt.Errorf("constant contract call failed: %w", err)
	}
	if constantResult.Result == nil || !constantResult.Result.Result {
		msg := "unknown error"
		if constantResult.Result != nil {
			msg = string(constantResult.Result.GetMessage())
		}
		return nil, fmt.Errorf("constant contract validation failed: %s", msg)
	}

	// 创建交易体
	txExt, err := e.client.TriggerContract(e.signer.TronAddress(), contractAddr, data)
	if err != nil {
		return nil, fmt.Errorf("failed to trigger contract: %w", err)
	}

	if txExt.Result == nil || !txExt.Result.Result {
		msg := "unknown error"
		if txExt.Result != nil {
			msg = string(txExt.Result.GetMessage())
		}
		return nil, fmt.Errorf("trigger contract failed: %s", msg)
	}

	// 设置 fee limit
	if txExt.Transaction != nil && txExt.Transaction.RawData != nil {
		txExt.Transaction.RawData.FeeLimit = feeLimits["submitBatch"]
	}

	return txExt, nil
}

// sendTx 签名并发送交易
func (e *TransactionExecutor) sendTx(ctx context.Context, txExt *api.TransactionExtention) (string, error) {
	// 签名交易
	signedTx, err := e.signer.SignTronTx(ctx, txExt.Transaction)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// 广播交易
	result, err := e.client.client.BroadcastTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	if !result.Result {
		return "", fmt.Errorf("broadcast failed: %s", string(result.Message))
	}

	// 计算交易 ID
	txID := hex.EncodeToString(txExt.Txid)

	// 跟踪交易
	e.txTracker.Track(txID, e.signer.TronAddress().String(), 0)

	return txID, nil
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

	// 编码参数
	data, err := method.Inputs.Pack(
		newRelayers,
		msg.NewPowers,
		msg.NewRelayerNonce,
		currentRelayers,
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

	// 构建交易
	txExt, err := e.buildTx(ctx, "updateRelayerSet", append(method.ID, data...))
	if err != nil {
		return fmt.Errorf("failed to build transaction: %w", err)
	}

	// 发送交易
	_, err = e.sendTx(ctx, txExt)
	if err != nil {
		return fmt.Errorf("failed to send transaction: %w", err)
	}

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

	// 编码参数
	data, err := method.Inputs.Pack(
		relayers,
		msg.Powers,
		msg.Vs,
		msg.Rs,
		msg.Ss,
		msg.Amounts,
		receivers,
		msg.Fees,
		msg.CompositeNonce,
		common.HexToAddress(msg.RawEvent.TokenContract),
		msg.BatchTimeout,
		e.signer.TronAddress(), // feeReceiver
	)
	if err != nil {
		return fmt.Errorf("failed to pack submitBatch params: %w", err)
	}

	e.logger.Debug("Encoded submitBatch data", map[string]any{
		"data": fmt.Sprintf("%x", data),
	})

	// 构建交易
	txExt, err := e.buildTx(ctx, "submitBatch", append(method.ID, data...))
	if err != nil {
		return fmt.Errorf("failed to build transaction: %w", err)
	}

	// 发送交易
	_, err = e.sendTx(ctx, txExt)
	if err != nil {
		return fmt.Errorf("failed to send transaction: %w", err)
	}

	return nil
}
