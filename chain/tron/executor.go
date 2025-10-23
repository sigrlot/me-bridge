package tron

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

var feeLimits = map[string]int64{
	"transfer": 21000,
	"BatchOut": 60000,
}

var contractABI abi.ABI

// TransactionExecutor 实现 relay.Executor 接口，执行 Tron 链上的跨链交易
type TransactionExecutor struct {
	client       *Client
	contractAddr string
	contractABI  abi.ABI
	signer       signer.TronSigner
	feeCalc      relay.FeeCalculator
	errCh        chan error
	logger       *log.Logger

	txTracker *chain.TxTracker // 交易跟踪器

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// 执行统计
	executedCount atomic.Uint64
	failedCount   atomic.Uint64
}

// NewTransactionExecutor 创建新的 Tron 交易执行器
func NewTransactionExecutor(
	client *Client,
	contractAddr string,
	signer signer.TronSigner,
	feeCalc relay.FeeCalculator,
	txTracker *chain.TxTracker,
) *TransactionExecutor {
	return &TransactionExecutor{
		client:       client,
		contractAddr: contractAddr,
		signer:       signer,
		feeCalc:      feeCalc,
		txTracker:    txTracker,
		logger:       log.WithComponent("tron-executor"),
	}
}

// Start 启动执行器
func (e *TransactionExecutor) Start(errCh chan error) error {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.errCh = errCh

	// 检查账户余额
	balance, err := e.client.GetBalance(e.signer.TronAddress())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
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

// Execute 执行单个消息
func (e *TransactionExecutor) Execute(ctx context.Context, msg relay.Message) error {
	switch m := msg.(type) {
	case relay.BatchOutMsg:
		return e.executeBatchOut(ctx, m)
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

	e.logger.Info("Tron TransactionExecutor stopped", map[string]any{
		"executedCount": e.executedCount.Load(),
		"failedCount":   e.failedCount.Load(),
	})
	return nil
}

// Health 返回执行器健康状态
func (e *TransactionExecutor) Health() (*relay.ExecutorHealth, error) {
	// 获取账户余额
	balance, err := e.client.GetBalance(e.signer.TronAddress())
	if err != nil {
		return &relay.ExecutorHealth{
			ChainID:      e.client.chainID,
			CurrentNonce: 0, // Tron 没有 nonce 概念
			Balance:      big.NewInt(0),
			IsHealthy:    false,
			Error:        err,
		}, err
	}

	return &relay.ExecutorHealth{
		ChainID:      e.client.chainID,
		CurrentNonce: 0, // Tron 没有 nonce 概念
		Balance:      balance,
		IsHealthy:    true,
		Error:        nil,
	}, nil
}

// CallContract 发送交易调用合约
func (e *TransactionExecutor) callContract(ctx context.Context, methodName string, args ...interface{}) (string, error) {
	// 构造交易信息
	data, err := e.contractABI.Pack(methodName, args...)
	if err != nil {
		return "", fmt.Errorf("failed to pack method arguments: %w", err)
	}
	contractAddress, err := address.Base58ToAddress(e.contractAddr)
	if err != nil {
		return "", fmt.Errorf("invalid contract address: %w", err)
	}
	contractCall := &core.TriggerSmartContract{
		OwnerAddress:    e.signer.TronAddress(),
		ContractAddress: contractAddress.Bytes(),
		Data:            data,
		CallValue:       0,
	}

	// 模拟执行并评估能量消耗
	// TODO: 直接构造交易时设置能量限制
	txExt, err := e.client.client.Client.TriggerContract(ctx, contractCall)
	if err != nil {
		return "", fmt.Errorf("failed to trigger contract: %w", err)
	}
	if txExt.Result == nil || !txExt.Result.Result {
		return "", fmt.Errorf("trigger contract failed: %s", string(txExt.Result.GetMessage()))
	}

	// 设置交易参数
	if txExt.Transaction.RawData != nil {
		txExt.Transaction.RawData.FeeLimit = feeLimits["BatchOut"]
		// 无效：手动设置时间戳，确保交易的唯一性和顺序
		// txExt.Transaction.RawData.Timestamp = c.getTimeSquence()
	}

	// 签名交易
	tx, err := e.signer.SignTronTx(ctx, txExt.Transaction)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// 广播交易
	result, err := e.client.client.Broadcast(tx)
	if err != nil {
		return "", fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	if !result.Result {
		return "", fmt.Errorf("broadcast failed: %s", string(result.Message))
	}

	// 计算交易 ID
	txID := hex.EncodeToString(txExt.Txid)
	e.logger.Info("Transaction sent", map[string]any{
		"txID":   txID,
		"method": methodName,
	})

	return txID, nil
}

// executeBatchOut 执行批量跨出消息
func (e *TransactionExecutor) executeBatchOut(ctx context.Context, msg relay.BatchOutMsg) error {
	e.logger.Debug("Executing batch out message", map[string]any{
		"compositeNonce0": msg.CompositeNonce[0].String(),
		"compositeNonce1": msg.CompositeNonce[1].String(),
		"relayersCount":   len(msg.Relayers),
		"receiversCount":  len(msg.Recivers),
	})

	// 准备地址列表
	relays := make([]common.Address, len(msg.Relayers))
	for i, r := range msg.Relayers {
		relays[i] = common.HexToAddress(r)
	}

	receivers := make([]common.Address, len(msg.Recivers))
	for i, r := range msg.Recivers {
		receivers[i] = common.HexToAddress(r)
	}

	// 调用合约方法
	txId, err := e.callContract(ctx,
		"SubmitBatch",
		relays,
		msg.Powers,
		msg.V,
		msg.R,
		msg.S,
		msg.Amounts,
		receivers,
		msg.Fees,
		msg.CompositeNonce,
		common.HexToAddress(msg.Token),
		new(big.Int).SetUint64(msg.BatchTimeout),
		common.HexToAddress(msg.FeeReceiver),
	)
	if err != nil {
		e.failedCount.Add(1)
		e.logger.Error("Failed to submit batch transaction", map[string]any{
			"error": err,
		})
		return fmt.Errorf("failed to submit batch transaction: %w", err)
	}

	// 成功发送交易
	e.executedCount.Add(1)

	// 跟踪交易
	e.txTracker.Track(txId, e.signer.TronAddress().String(), 0)

	e.logger.Info("SubmitBatch transaction sent", map[string]any{
		"txHash": txId,
	})

	return nil
}
