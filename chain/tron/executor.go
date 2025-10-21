package tron

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/common"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

// TransactionExecutor 实现 relay.Executor 接口，执行 Tron 链上的跨链交易
type TransactionExecutor struct {
	client  *Client
	signer  signer.TronSigner
	feeCalc relay.FeeCalculator
	logger  log.Logger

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
	signer signer.TronSigner,
	feeCalc relay.FeeCalculator,
	logger log.Logger,
) *TransactionExecutor {
	return &TransactionExecutor{
		client:  client,
		signer:  signer,
		feeCalc: feeCalc,
		logger:  logger,
	}
}

// Start 启动执行器
func (e *TransactionExecutor) Start(ctx context.Context) error {
	e.ctx, e.cancel = context.WithCancel(ctx)

	// 检查账户余额
	balance, err := e.client.GetBalance(e.signer.TronAddress())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}
	e.logger.Info("Tron Executor balance check", map[string]any{
		"address": e.signer.TronAddress().String(),
		"balance": balance.String(),
	})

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
	txId, err := e.client.TriggerContract(ctx,
		e.signer,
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

	e.logger.Info("SubmitBatch transaction sent", map[string]any{
		"txHash": txId,
	})

	return nil
}
