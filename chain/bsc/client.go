package bsc

import (
	"context"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/st-chain/me-bridge-contract/abigen/eth"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
)

var _ relay.InEndpoint = (*Client)(nil)

// BSC 客户端
type Client struct {
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped atomic.Bool

	// 基础属性
	chainID  *big.Int
	rpcURI   string
	wsURI    string
	client   *ethclient.Client
	wsClient *ethclient.Client

	// 合约
	contract        *eth.BridgeLogicETH
	contractAddress string
	contractABI     abi.ABI

	// gas
	gasPrice           atomic.Uint64
	maxGasPrice        uint64
	priceUpdatedAt     time.Time
	priceCacheDuration time.Duration

	minBalance *big.Int // 最小BSC余额预留

	// TODO: 和signer放到一起
	nonce atomic.Uint64

	timeout time.Duration
	logger  *log.Logger
}

// 创建新的 BSC 客户端实例
func NewClient(
	chainID *big.Int,
	rpcURI,
	wsURI,
	contractAddress string,
	contractABI abi.ABI,
	maxGasPrice uint64,
) *Client {
	ctx, cancel := context.WithCancel(context.Background())

	return &Client{
		ctx:             ctx,
		cancel:          cancel,
		chainID:         chainID,
		rpcURI:          rpcURI,
		wsURI:           wsURI,
		contractAddress: contractAddress,
		contractABI:     contractABI,

		maxGasPrice:        maxGasPrice,
		priceCacheDuration: 60 * time.Second,
		timeout:            30 * time.Second,
		logger:             log.WithComponent("bsc-client"),
	}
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

	contract, err := eth.NewBridgeLogicETH(common.HexToAddress(c.contractAddress), c.client)
	if err != nil {
		c.client.Close()
		c.wsClient.Close()
		return err
	}
	c.contract = contract

	c.UpdateGasPriceLoop()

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

// GetLatestHeight 获取最新区块高度
func (c *Client) GetLatestHeight() (*big.Int, error) {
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
func (c *Client) GetGasPrice() uint64 {
	return c.gasPrice.Load()
}

// UpdateGasPrice 从节点获取最新的gas价格并更新缓存
func (c *Client) UpdateGasPrice() {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	gasPrice, err := c.client.SuggestGasPrice(ctx)
	if err != nil {
		c.logger.Warn("Failed to update gas price", map[string]any{"error": err})
		return
	}

	if c.maxGasPrice != 0 && gasPrice.Cmp(new(big.Int).SetUint64(c.maxGasPrice)) > 0 {
		gasPrice = new(big.Int).SetUint64(c.maxGasPrice)
	}

	c.gasPrice.Store(gasPrice.Uint64())
	c.priceUpdatedAt = time.Now()
	c.logger.Debug("Gas price updated", map[string]any{"gasPrice": gasPrice.Uint64()})
}

// UpdateGasPriceLoop 在后台协程中循环更新Gas价格
func (c *Client) UpdateGasPriceLoop() {
	c.UpdateGasPrice()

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
				c.UpdateGasPrice()
			}
		}
	}()
}

// WaitTransactionReceipt 等待交易上链并返回回执
func (c *Client) WaitTransactionReceipt(txHash common.Hash) (*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	for {
		receipt, err := c.client.TransactionReceipt(ctx, txHash)
		if err == nil {
			return receipt, nil
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
			// 继续轮询
		}
	}
}
