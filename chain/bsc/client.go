package bsc

import (
	"context"
	"math/big"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/st-chain/me-bridge-contract/abigen/eth"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
)

var _ relay.InEndpoint = (*Client)(nil)

// BSC 客户端（与 Binance Smart Chain 交互）
type Client struct {
	chainID *big.Int
	rpcURI  string
	wsURI   string
	address string

	latestHeight uint64
	cancel       context.CancelFunc // 用于停止区块高度跟踪

	Client   *ethclient.Client
	WsClient *ethclient.Client
	contract *eth.BridgeLogicETH

	nonce atomic.Uint64

	timeout time.Duration
	logger  *log.Logger
}

// 创建新的 BSC 客户端实例
func NewClient(chainID *big.Int, rpcURI, wsURI, proxyAddress string) (*Client, error) {
	// 连接到 BSC 节点
	client, err := ethclient.Dial(rpcURI)
	if err != nil {
		return nil, err
	}

	wsClient, err := ethclient.Dial(wsURI)
	if err != nil {
		client.Close()
		return nil, err
	}
	// TODO: 持有key并初始化nonce？

	contract, err := eth.NewBridgeLogicETH(common.HexToAddress(proxyAddress), client)
	if err != nil {
		client.Close()
		wsClient.Close()
		return nil, err
	}

	return &Client{
		chainID: chainID,
		rpcURI:  rpcURI,
		wsURI:   wsURI,
		address: proxyAddress,

		Client:   client,
		WsClient: wsClient,
		contract: contract,

		timeout: 30 * time.Second,
		logger:  log.WithComponent("bsc-client"),
	}, nil
}

func (c *Client) LatestHeight() uint64 {
	return c.latestHeight
}

// 跟踪最新区块高度
func (c *Client) TrackHeight() error {
	c.logger.Debug("Starting to track latest block height")

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel

	headers := make(chan *types.Header)
	sub, err := c.WsClient.SubscribeNewHead(ctx, headers)
	if err != nil {
		c.logger.Error("Failed to subscribe to new block", map[string]any{
			"wsurl": c.wsURI,
			"error": err,
		})
		return err
	}

	go func() {
		defer sub.Unsubscribe()
		for {
			select {
			case <-ctx.Done():
				c.logger.Debug("Stopping block height tracking")
				return
			case err := <-sub.Err():
				// TODO: 这里会出什么问题？（考虑重连）
				c.logger.Error("Subscription error", map[string]any{
					"wsurl": c.wsURI,
					"error": err,
				})
				return
			case header := <-headers:
				c.latestHeight = header.Number.Uint64()
			}
		}
	}()

	return nil
}

// 获取地址的 nonce
func (c *Client) GetNonce(address string) (uint64, error) {
	return c.Client.PendingNonceAt(context.Background(), common.HexToAddress(address))
}

// 获取最新区块高度
func (c *Client) GetLatestHeight() (*big.Int, error) {
	header, err := c.Client.HeaderByNumber(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	return header.Number, nil
}

// 等待交易上链并返回回执
func (c *Client) WaitTransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
	for {
		receipt, err := c.Client.TransactionReceipt(ctx, txHash)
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

// 关闭客户端连接
func (c *Client) Close() {
	if c.Client != nil {
		c.Client.Close()
	}
	if c.WsClient != nil {
		c.WsClient.Close()
	}
}
