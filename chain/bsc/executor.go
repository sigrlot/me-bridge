package bsc

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

// Gas limits for different operations
var gasLimits = map[string]uint64{
	"transfer": 21000,
	"BatchOut": 60000,
}

// TransactionExecutor 实现 relay.Executor 接口，执行 BSC 链上的跨链交易
type TransactionExecutor struct {
	client  *Client
	signer  signer.ETHSigner
	feeCalc relay.FeeCalculator
	logger  log.Logger

	nonce    atomic.Uint64
	gasPrice atomic.Uint64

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
	signer signer.ETHSigner,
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

	// 检查余额
	balance, err := e.client.GetBalance(e.signer.EthAddress().Hex())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}
	e.logger.Info("BSC Executor balance check", map[string]any{
		"address": e.signer.EthAddress().Hex(),
		"balance": balance.String(),
	})

	// 初始化 nonce
	nonce, err := e.client.GetNonce(e.signer.EthAddress().Hex())
	if err != nil {
		return fmt.Errorf("failed to get nonce: %w", err)
	}
	e.nonce.Store(nonce)

	// 初始化 gas price
	gasPrice := e.client.gasPrice.Load()
	e.gasPrice.Store(gasPrice)

	e.logger.Info("BSC TransactionExecutor started", map[string]any{
		"address":  e.signer.EthAddress().Hex(),
		"nonce":    nonce,
		"gasPrice": gasPrice,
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

	e.logger.Info("BSC TransactionExecutor stopped", map[string]any{
		"executedCount": e.executedCount.Load(),
		"failedCount":   e.failedCount.Load(),
	})
	return nil
}

// Health 返回执行器健康状态
func (e *TransactionExecutor) Health() (*relay.ExecutorHealth, error) {
	// 获取账户余额
	balance, err := e.client.GetBalance(e.signer.EthAddress().Hex())
	if err != nil {
		return &relay.ExecutorHealth{
			ChainID:      e.client.chainID,
			CurrentNonce: e.nonce.Load(),
			Balance:      big.NewInt(0),
			IsHealthy:    false,
			Error:        err,
		}, err
	}

	return &relay.ExecutorHealth{
		ChainID:      e.client.chainID,
		CurrentNonce: e.nonce.Load(),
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

	// 获取当前 nonce 和 gas price
	currentNonce := e.nonce.Load()
	currentGasPrice := e.gasPrice.Load()

	// 构造交易选项
	opts := &bind.TransactOpts{
		From:     e.signer.EthAddress(),
		Nonce:    new(big.Int).SetUint64(currentNonce),
		Value:    big.NewInt(0),
		GasPrice: new(big.Int).SetUint64(currentGasPrice),
		GasLimit: gasLimits["BatchOut"],
		Context:  ctx,
		Signer: func(address common.Address, tx *types.Transaction) (*types.Transaction, error) {
			signedTx, err := e.signer.SignEthTx(ctx, tx, e.client.chainID)
			if err != nil {
				return nil, fmt.Errorf("failed to sign transaction: %w", err)
			}
			return signedTx, nil
		},
	}

	// 调用合约方法
	tx, err := e.client.contract.SubmitBatch(
		opts,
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
			"nonce": currentNonce,
		})
		return fmt.Errorf("failed to submit batch transaction: %w", err)
	}

	// 成功发送交易
	e.nonce.Add(1)
	e.executedCount.Add(1)

	e.logger.Info("SubmitBatch transaction sent", map[string]any{
		"txHash":   tx.Hash().Hex(),
		"nonce":    currentNonce,
		"gasPrice": currentGasPrice,
	})

	return nil
}
