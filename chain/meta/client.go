package meta

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"

	rpcclient "github.com/cometbft/cometbft/rpc/client/http"
	"github.com/cosmos/cosmos-sdk/client/grpc/tmservice"
	"github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

var DefaultDenom = "MEC"

var _ chain.Client = (*Client)(nil)

type Client struct {
	chainID   string
	rpcURI    string
	grpcURI   string
	timeout   time.Duration
	rpcClient *rpcclient.HTTP
	logger    *log.Logger

	conn    *grpc.ClientConn
	gravity gravitypes.QueryClient
	tm      tmservice.ServiceClient
	auth    authtypes.QueryClient
	tx      tx.ServiceClient
	bank    banktypes.QueryClient

	currentHeight atomic.Uint64

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped atomic.Bool
}

// NewClient 创建 Meta 链客户端
func NewClient(chainID string, grpcURI, rpcURI string, timeout time.Duration) (*Client, error) {
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	// 创建RPC客户端
	rpcClient, err := rpcclient.New(rpcURI, "/websocket")
	if err != nil {
		return nil, fmt.Errorf("failed to create RPC client: %w", err)
	}
	err = rpcClient.Start()
	if err != nil {
		return nil, fmt.Errorf("failed to start RPC client: %w", err)
	}

	// 创建gRPC客户端
	conn, err := newConn(rpcURI, timeout)
	if err != nil {
		return nil, fmt.Errorf("failed to create gRPC connection: %w", err)
	}

	client := &Client{
		chainID:   chainID,
		rpcURI:    rpcURI,
		grpcURI:   grpcURI,
		timeout:   timeout,
		rpcClient: rpcClient,
		logger:    log.WithComponent("meta-client"),

		conn:    conn,
		gravity: gravitypes.NewQueryClient(conn),
		tm:      tmservice.NewServiceClient(conn),
		auth:    authtypes.NewQueryClient(conn),
		tx:      tx.NewServiceClient(conn),
		bank:    banktypes.NewQueryClient(conn),
	}

	return client, nil
}

// newConn 创建 gRPC 连接
func newConn(target string, timeout time.Duration) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             timeout,
			PermitWithoutStream: true,
		}),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  1 * time.Second,
				Multiplier: 1.6,
				MaxDelay:   120 * time.Second,
			},
			MinConnectTimeout: timeout,
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallSendMsgSize(100*1024*1024),
			grpc.MaxCallRecvMsgSize(100*1024*1024),
		),
	)
	if err != nil {
		return nil, err
	}

	return conn, nil
}

// Init 初始化客户端
func (c *Client) Init() error {
	c.ctx, c.cancel = context.WithCancel(context.Background())

	// 启动监控循环
	c.updateState()
	go c.updateLoop()

	return nil
}

// Name 返回客户端名称
func (c *Client) Name() string {
	return "meta"
}

// updateLoop 启动更新循环
// 重要：用于支持节点区块落后自动报警/更新
func (c *Client) updateLoop() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()

		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ticker.C:
				if err := c.updateState(); err != nil {
					c.logger.Warn("failed to update client state", map[string]any{
						"client": c.Name(),
						"error":  err,
					})
				}
			}
		}
	}()
}

// updateState 从节点获取最新的状态信息
func (c *Client) updateState() error {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	h, err := c.tm.GetLatestBlock(ctx, &tmservice.GetLatestBlockRequest{})
	if err != nil {
		return err
	}
	c.currentHeight.Store(uint64(h.SdkBlock.Header.Height))
	return nil
}

// Close 关闭并退出客户端
func (c *Client) Close() error {
	if c.stopped.Load() {
		return nil
	}

	c.stopped.Store(true)
	c.cancel()
	c.wg.Wait()

	c.conn.Close()
	return nil
}

// LatestHeight 获取最新区块高度（从缓存）
func (c *Client) LatestHeight() uint64 {
	return c.currentHeight.Load()
}

func (c *Client) GetBalance(address string) (*big.Int, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	req := &banktypes.QueryBalanceRequest{
		Address: address,
		Denom:   DefaultDenom,
	}
	resp, err := c.bank.Balance(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get balance: %w", err)
	}

	return resp.Balance.Amount.BigInt(), nil
}

func (c *Client) GetAccountInfo(address string) (authtypes.AccountI, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	req := &authtypes.QueryAccountInfoRequest{
		Address: address,
	}
	resp, err := c.auth.AccountInfo(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get account info: %w", err)
	}

	return resp.Info, nil
}

// WaitTransactionResponse 等待交易上链并返回回执
func (c *Client) WaitTransactionResponse(txHash string, timeout time.Duration) (*types.TxResponse, error) {
	ctx, cancel := context.WithTimeout(c.ctx, timeout)
	defer cancel()

	for {
		resp, err := c.tx.GetTx(ctx, &tx.GetTxRequest{
			Hash: txHash,
		})
		if err == nil {
			return resp.TxResponse, nil
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
			// 继续轮询
		}
	}
}

func (c *Client) CheckTransaction(trackedTx *chain.TrackedTx, timeout time.Duration) error {
	resp, err := c.WaitTransactionResponse(trackedTx.Hash, timeout)
	if err != nil {
		return err
	}

	if resp.Code != 0 {
		// TODO: 获取失败原因
		trackedTx.Error = fmt.Errorf("transaction %s failed", trackedTx.Hash)
	}

	return nil
}
