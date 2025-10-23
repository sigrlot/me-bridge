package bsc

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/st-chain/me-bridge-contract/abigen/eth"
	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

// gasLimits 定义了不同交易类型的默认 Gas 限制
var gasLimits = map[string]uint64{
	"transfer": 21000,
	"BatchOut": 60000,
}

var contractABI abi.ABI

// TransactionExecutor 实现 relay.Executor 接口，执行 BSC 链上的跨链交易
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
	feeCalc     relay.FeeCalculator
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
	feeCalc relay.FeeCalculator,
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

// Start 启动执行器
func (e *TransactionExecutor) Start(errCh chan error) error {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.errCh = errCh

	contract, err := eth.NewBridgeLogicETH(common.HexToAddress(e.contractAddr), e.client.client)
	if err != nil {
		return err
	}
	e.contract = contract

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
	nonce := e.nonce.Load()
	gasPrice := e.client.GasPrice()
	if e.maxGasPrice != nil && gasPrice.Cmp(e.maxGasPrice) > 0 {
		gasPrice = e.maxGasPrice
	}

	// 构造交易选项
	opts := &bind.TransactOpts{
		From:     e.signer.EthAddress(),
		Nonce:    new(big.Int).SetUint64(nonce),
		Value:    big.NewInt(0),
		GasPrice: gasPrice,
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
	tx, err := e.contract.SubmitBatch(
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
			"nonce": nonce,
		})
		return fmt.Errorf("failed to submit batch transaction: %w", err)
	}

	// 成功发送交易
	e.nonce.Add(1)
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
