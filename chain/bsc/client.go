package bsc

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
)

var _ chain.Client = (*Client)(nil)

// BSC 客户端
type Client struct {
	chainID *big.Int
	rpc     string
	client  *ethclient.Client
	timeout time.Duration
	logger  *log.Logger

	currentHeight   atomic.Uint64
	currentGasPrice atomic.Uint64
	maxGasPrice     uint64 // GasPrice上限（wei）

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped atomic.Bool
}

// 创建新的 BSC 客户端实例
func NewClient(
	chainID *big.Int,
	rpc string,
	timeout time.Duration,
) *Client {
	ctx, cancel := context.WithCancel(context.Background())

	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &Client{
		chainID: chainID,
		rpc:     rpc,
		timeout: timeout,
		logger:  log.WithComponent("bsc-client"),

		ctx:    ctx,
		cancel: cancel,
	}
}

func (c *Client) Name() string {
	return "bsc"
}

// Init 初始化客户端
func (c *Client) Init() error {
	client, err := ethclient.Dial(c.rpc)
	if err != nil {
		return err
	}

	c.client = client

	c.updateState()   // 初始化状态
	go c.updateLoop() // 启动监控循环

	c.logger.Info("Connected to BSC node", map[string]any{
		"chainID": c.chainID.String(),
		"rpcURI":  c.rpc,
	})

	return nil
}

// updateLoop 启动更新循环
// 重要：用于支持节点区块落后自动报警/更新
func (c *Client) updateLoop() {
	// 启动 Gas 价格更新循环
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()

		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-c.ctx.Done():
				c.logger.Info("Gas price updater stopped")
				return
			case <-ticker.C:
				if err := c.updateState(); err != nil {
					c.logger.Error("Failed to update gas price", map[string]any{"error": err})
				}
			}
		}
	}()
}

// updateState 从节点获取最新的状态信息
func (c *Client) updateState() error {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	// 获取最新区块高度
	header, err := c.client.HeaderByNumber(ctx, nil)
	if err != nil {
		c.logger.Warn("Failed to update latest height", map[string]any{"error": err})
		return err
	}
	c.currentHeight.Store(header.Number.Uint64())

	// 获取最新 Gas 价格
	gasPrice, err := c.client.SuggestGasPrice(ctx)
	if err != nil {
		c.logger.Warn("Failed to update gas price", map[string]any{"error": err})
		return err
	}

	// 应用 Gas Price 上限
	maxGasPrice := new(big.Int).SetUint64(c.maxGasPrice)
	if maxGasPrice.Cmp(big.NewInt(0)) > 0 && gasPrice.Cmp(maxGasPrice) > 0 {
		gasPrice = maxGasPrice
	}
	c.currentGasPrice.Store(gasPrice.Uint64())

	c.logger.Debug("Gas price updated", map[string]any{"gasPrice": gasPrice.String()})

	return nil
}

// Close 关闭并退出客户端
func (c *Client) Close() error {
	if c.stopped.Load() {
		return nil
	}

	c.stopped.Store(true)
	c.cancel() // 等待所有协程退出
	c.wg.Wait()

	c.client.Close()

	c.logger.Info("BSC client closed")
	return nil
}

// LatestHeight 获取最新区块高度
func (c *Client) LatestHeight() uint64 {
	return c.currentHeight.Load()
}

// GasPrice 获取gas价格
func (c *Client) GasPrice() uint64 {
	return c.currentGasPrice.Load()
}

// GetBalance 获取地址余额
func (c *Client) GetBalance(address string) (*big.Int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	return c.client.BalanceAt(ctx, common.HexToAddress(address), nil)
}

// GetNonce 获取地址的nonce
func (c *Client) GetNonce(address string) (uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	return c.client.PendingNonceAt(ctx, common.HexToAddress(address))
}

// WaitTransactionReceipt 等待交易上链并返回回执
func (c *Client) WaitTransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
	for {
		receipt, err := c.client.TransactionReceipt(ctx, txHash)
		if err == nil {
			return receipt, nil
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
			// 继续轮询
		}
	}
}

// CheckTransaction 检查并更新交易状态
func (c *Client) CheckTransaction(ctx context.Context, trackedTx *chain.TrackedTx) error {
	txHash := common.HexToHash(trackedTx.Hash)
	receipt, err := c.WaitTransactionReceipt(ctx, txHash)
	if err != nil {
		return err
	}

	if receipt.Status == types.ReceiptStatusFailed {
		// TODO: 获取失败原因
		trackedTx.Error = fmt.Errorf("transaction %s failed", trackedTx.Hash)
	}

	return nil
}
