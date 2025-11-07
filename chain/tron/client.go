package tron

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/client"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/api"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
)

var _ chain.Client = (*Client)(nil)

// Tron 客户端
type Client struct {
	chainID *big.Int
	rpcURI  string
	client  *client.GrpcClient
	timeout time.Duration
	logger  *log.Logger

	// 当前区块高度
	currentHeight atomic.Uint64

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped atomic.Bool
}

// NewClient 创建新的 Tron 客户端实例
func NewClient(
	chainID *big.Int,
	rpcURI string,
	timeout time.Duration,
) *Client {
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &Client{
		chainID: chainID,
		rpcURI:  rpcURI,
		timeout: timeout,
		logger:  log.WithComponent("tron-client"),
	}
}

// Init 初始化客户端
func (c *Client) Init() error {
	c.ctx, c.cancel = context.WithCancel(context.Background())

	// 连接 Tron 节点
	cli := client.NewGrpcClient(c.rpcURI)
	cli.SetTimeout(c.timeout)
	err := cli.Start(grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	c.client = cli

	// 启动监控循环
	c.updateState()
	go c.updateLoop()

	c.logger.Info("Connected to Tron node", map[string]any{
		"rpcURI": c.rpcURI,
	})

	return nil
}

// Name 返回客户端名称
func (c *Client) Name() string {
	return "tron"
}

// updateLoop 启动更新循环
// 重要：用于支持节点区块落后自动报警/更新
func (c *Client) updateLoop() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()

		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-c.ctx.Done():
				c.logger.Info("Block height updater stopped")
				return
			case <-ticker.C:
				if err := c.updateState(); err != nil {
					c.logger.Error("Failed to update block height", map[string]any{"error": err})
				}
			}
		}
	}()
}

// updateState 从节点获取最新的状态信息
func (c *Client) updateState() error {
	// 注意：不需要传入ctx，因为在Init的时候已经设置
	block, err := c.client.GetNowBlock()
	if err != nil {
		c.logger.Warn("Failed to update latest height", map[string]any{"error": err})
		return err
	}

	height := uint64(block.GetBlockHeader().GetRawData().GetNumber())
	c.currentHeight.Store(height)

	c.logger.Debug("Block height updated", map[string]any{"height": height})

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

	c.client.Stop()

	c.logger.Info("Tron client closed")
	return nil
}

// LatestHeight 获取最新区块高度（从缓存）
func (c *Client) LatestHeight() uint64 {
	return c.currentHeight.Load()
}

// GetAccount 获取账户信息
func (c *Client) GetAccount(addr address.Address) (*core.Account, error) {
	account, err := c.client.GetAccount(addr.Hex())
	if err != nil {
		return nil, err
	}
	return account, nil
}

// GetBalance 获取账户余额
func (c *Client) GetBalance(addr address.Address) (*big.Int, error) {
	account, err := c.GetAccount(addr)
	if err != nil {
		return nil, err
	}
	return big.NewInt(account.GetBalance()), nil
}

// GetAccountResource 获取账户资源
func (c *Client) GetAccountResource(addr string) (*api.AccountResourceMessage, error) {
	return c.client.GetAccountResource(addr)
}

// WaitTransactionInfo 等待交易上链并返回回执
func (c *Client) WaitTransactionInfo(txHash string, timeout time.Duration) (*core.TransactionInfo, error) {
	ctx, cancel := context.WithTimeout(c.ctx, timeout)
	defer cancel()

	for {
		// 查询交易信息
		transactionInfo, err := c.client.GetTransactionInfoByID(txHash)
		if err == nil && transactionInfo.Receipt != nil {
			return transactionInfo, nil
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
func (c *Client) CheckTransaction(trackedTx *chain.TrackedTx, timeout time.Duration) error {
	txInfo, err := c.WaitTransactionInfo(trackedTx.Hash, timeout)
	if err != nil {
		// 交易未找到或查询失败
		trackedTx.Success = false
		trackedTx.Error = fmt.Errorf("failed to get transaction info: %w", err)
		return err
	}

	// 检查交易回执
	if txInfo.Receipt == nil {
		trackedTx.Success = false
		trackedTx.Error = fmt.Errorf("transaction receipt is nil")
		return trackedTx.Error
	}

	// Result == SUCCESS 表示成功
	if txInfo.Receipt.Result == core.Transaction_Result_SUCCESS {
		trackedTx.Success = true
		trackedTx.Error = nil
		return nil
	}

	// 交易失败
	trackedTx.Success = false
	trackedTx.Error = fmt.Errorf("transaction %s failed with result: %s",
		trackedTx.Hash, txInfo.Receipt.Result.String())
	return trackedTx.Error
}
