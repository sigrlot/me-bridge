package bsc

import (
	"context"
	"math/big"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/st-chain/me-bridge-contract/abigen/eth"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

var _ relay.InEndpoint = (*Client)(nil)

// BSC 客户端（与 Binance Smart Chain 交互）
type Client struct {
	chainID *big.Int
	rpcURI  string
	wsURI   string
	address string

	Client      *ethclient.Client
	WsClient    *ethclient.Client
	contract    *eth.BridgeLogicETH
	contractABI abi.ABI

	ctx    context.Context
	cancel context.CancelFunc

	signer signer.Signer // TODO: 删除
	nonce  atomic.Uint64

	timeout time.Duration
	stopCh  chan struct{}

	// currentHeight uint64
	// statusStore   store.StateStore

	logger *log.Logger
}

// 创建新的 BSC 客户端实例
func NewClient(chainID *big.Int, rpcURI, wsURI, contractAddress string, contractABI abi.ABI) (*Client, error) {
	ctx, cancel := context.WithCancel(context.Background())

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

	contract, err := eth.NewBridgeLogicETH(common.HexToAddress(contractAddress), client)
	if err != nil {
		client.Close()
		wsClient.Close()
		return nil, err
	}

	return &Client{
		chainID: chainID,
		rpcURI:  rpcURI,
		wsURI:   wsURI,
		address: contractAddress,

		Client:      client,
		WsClient:    wsClient,
		contract:    contract,
		contractABI: contractABI,

		ctx:    ctx,
		cancel: cancel,

		timeout: 30 * time.Second,
		logger:  log.WithComponent("bsc-client"),
	}, nil
}

// 获取最新区块高度
func (c *Client) GetLatestHeight() (*big.Int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	header, err := c.Client.HeaderByNumber(ctx, nil)
	if err != nil {
		return nil, err
	}
	return header.Number, nil
}

// 获取地址的 nonce
func (c *Client) GetNonce(address string) (uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	return c.Client.PendingNonceAt(ctx, common.HexToAddress(address))
}

// 等待交易上链并返回回执
func (c *Client) WaitTransactionReceipt(txHash common.Hash) (*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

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
