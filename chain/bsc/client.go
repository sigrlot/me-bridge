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
	chainID  *big.Int
	rpcURI   string
	wsURI    string
	client   *ethclient.Client
	wsClient *ethclient.Client

	logger  *log.Logger
	timeout time.Duration

	// Gas 价格缓存
	gasPrice           atomic.Pointer[big.Int]
	priceUpdatedAt     time.Time
	priceCacheDuration time.Duration

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped atomic.Bool
}

// 创建新的 BSC 客户端实例
func NewClient(
	chainID *big.Int,
	rpcURI,
	wsURI string,
) *Client {
	ctx, cancel := context.WithCancel(context.Background())

	return &Client{
		chainID: chainID,
		rpcURI:  rpcURI,
		wsURI:   wsURI,

		logger:  log.WithComponent("bsc-client"),
		timeout: 30 * time.Second,

		priceCacheDuration: 60 * time.Second,
		ctx:                ctx,
		cancel:             cancel,
	}
}

func (c *Client) String() string {
	return "bsc"
}

// Connect 创建连接并初始化客户端
func (c *Client) Connect() error {
	client, err := ethclient.Dial(c.rpcURI)
	if err != nil {
		return err
	}
	c.client = client

	wsClient, err := ethclient.Dial(c.wsURI)
	if err != nil {
		c.client.Close()
		return err
	}
	c.wsClient = wsClient

	// 启动监控循环
	c.startMonitorLoops()

	c.logger.Info("Connected to BSC node", map[string]any{
		"rpcURI": c.rpcURI,
		"wsURI":  c.wsURI,
	})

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
	c.wsClient.Close()

	c.logger.Info("BSC client closed")
	return nil
}

// LatestHeight 获取最新区块高度
func (c *Client) LatestHeight() (*big.Int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	header, err := c.client.HeaderByNumber(ctx, nil)
	if err != nil {
		return nil, err
	}
	return header.Number, nil
}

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

// GetGasPrice 获取gas价格(缓存机制)
func (c *Client) GasPrice() *big.Int {
	return c.gasPrice.Load()
}

// UpdateGasPrice 从节点获取最新的gas价格并更新缓存
func (c *Client) UpdateGasPrice() error {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	gasPrice, err := c.client.SuggestGasPrice(ctx)
	if err != nil {
		c.logger.Warn("Failed to update gas price", map[string]any{"error": err})
		return err
	}

	c.gasPrice.Store(gasPrice)
	c.priceUpdatedAt = time.Now()
	c.logger.Debug("Gas price updated", map[string]any{"gasPrice": gasPrice.String()})

	return nil
}

// startMonitorLoops 启动所有监控循环
func (c *Client) startMonitorLoops() {
	// 首次更新
	c.UpdateGasPrice()

	// 启动 Gas 价格更新循环
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()

		ticker := time.NewTicker(c.priceCacheDuration)
		defer ticker.Stop()

		for {
			select {
			case <-c.ctx.Done():
				c.logger.Info("Gas price updater stopped")
				return
			case <-ticker.C:
				if err := c.UpdateGasPrice(); err != nil {
					c.logger.Error("Failed to update gas price", map[string]any{"error": err})
				}
			}
		}
	}()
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
	receipt, err := c.client.TransactionReceipt(ctx, txHash)
	if err != nil {
		return err
	}

	if receipt.Status == types.ReceiptStatusFailed {
		// TODO: 获取失败原因
		trackedTx.Error = fmt.Errorf("transaction %s failed", trackedTx.Hash)
	}

	return nil
}

func NewChainFactory(client chain.Client, config any) (EventListener, TransactionExecutor, error) {
	cfg, ok := config.(ChainConfig)


	EventListener := NewEventListener(client, contractAddress string, logger log.Logger)

	return NewEventListener(client), NewTransactionExecutor(client), nil
}
