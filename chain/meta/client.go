package meta

import (
	"context"
	"fmt"
	"log"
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
	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

var DefaultDenom = "MEC"

var _ chain.Client = (*Client)(nil)

type Client struct {
	chainID   string
	rpcURI    string
	grpcURI   string
	rpcClient *rpcclient.HTTP

	conn *grpc.ClientConn
	tm   tmservice.ServiceClient
	auth authtypes.QueryClient
	tx   tx.ServiceClient
	bank banktypes.QueryClient

	gravityQuery  gravitypes.QueryClient
	gravityServer gravitypes.MsgServer

	timeout time.Duration

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped atomic.Bool
}

func NewClient(chainID *big.Int, grpcURI, rpcURI string) (*Client, error) {
	ctx, cancel := context.WithCancel(context.Background())

	// 创建RPC客户端
	rpcClient, err := rpcclient.New(rpcURI, "/websocket")
	if err != nil {
		return nil, err
	}
	err = rpcClient.Start()
	if err != nil {
		return nil, err
	}

	// 创建gRPC客户端
	conn, err := NewGRPCConn(rpcURI, "hub")
	if err != nil {
		log.Fatalf("Failed to connect to node: %v", err)
	}

	client := &Client{
		chainID:   chainID,
		rpcURI:    rpcURI,
		grpcURI:   grpcURI,
		rpcClient: rpcClient,

		conn:          conn,
		tm:            tmservice.NewServiceClient(conn),
		auth:          authtypes.NewQueryClient(conn),
		tx:            tx.NewServiceClient(conn),
		bank:          banktypes.NewQueryClient(conn),
		gravityQuery:  gravitypes.NewQueryClient(conn),
		gravityServer: gravitypes.MsgServer()

		ctx:    ctx,
		cancel: cancel,
	}

	return client, nil
}

func NewGRPCConn(target string, clientName string) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             20 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  1 * time.Second,
				Multiplier: 1.6,
				MaxDelay:   120 * time.Second,
			},
			MinConnectTimeout: 20 * time.Second,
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

func (c *Client) Name() string {
	return "meta"
}

func (c *Client) LatestHeight() (*big.Int, error) {
	h, err := c.tm.GetLatestBlock(c.ctx, &tmservice.GetLatestBlockRequest{})
	if err != nil {
		return nil, err
	}
	return big.NewInt(h.SdkBlock.Header.Height), nil
}

func (c *Client) GetBalance(address string) (*big.Int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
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
	req := &authtypes.QueryAccountInfoRequest{
		Address: address,
	}
	resp, err := c.auth.AccountInfo(c.ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get account info: %w", err)
	}

	return resp.Info, nil
}

// WaitTransactionResponse 等待交易上链并返回回执
func (c *Client) WaitTransactionResponse(ctx context.Context, txHash string) (*types.TxResponse, error) {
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

func (c *Client) CheckTransaction(ctx context.Context, trackedTx *chain.TrackedTx) error {
	resp, err := c.WaitTransactionResponse(ctx, trackedTx.Hash)
	if err != nil {
		return err
	}

	if resp.Code != 0 {
		// TODO: 获取失败原因
		trackedTx.Error = fmt.Errorf("transaction %s failed", trackedTx.Hash)
	}

	return nil
}

func (c *Client) Close() {
	c.conn.Close()
}
