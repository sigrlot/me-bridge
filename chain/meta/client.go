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

	"github.com/cosmos/cosmos-sdk/client/grpc/tmservice"
	"github.com/cosmos/cosmos-sdk/types/tx"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/st-chain/me-bridge/chain"
	gravityypes "github.com/st-chain/me-hub/x/gravity/types"
)

var DefaultDenom = "MEC"

var _ chain.Client = (*Client)(nil)

type Client struct {
	chainID *big.Int
	rpcURI  string
	wsURI   string
	conn    *grpc.ClientConn
	timeout time.Duration

	tm      tmservice.ServiceClient
	auth    authtypes.QueryClient
	tx      tx.ServiceClient
	bank    banktypes.QueryClient
	gravity gravityypes.QueryClient

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped atomic.Bool
}

func (c *Client) Close() {
	c.conn.Close()
}

func NewConnection(target string, clientName string) (*grpc.ClientConn, error) {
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
			// grpc.WaitForReady(true),
		),
	)
	if err != nil {
		return nil, err
	}

	return conn, nil
}

func NewClient(chainID *big.Int, rpcURI string) (*Client, error) {
	ctx, cancel := context.WithCancel(context.Background())
	conn, err := NewConnection(rpcURI, "hub")
	if err != nil {
		log.Fatalf("Failed to connect to node: %v", err)
	}

	client := &Client{
		chainID: chainID,
		rpcURI:  rpcURI,
		conn:    conn,

		tm:      tmservice.NewServiceClient(conn),
		auth:    authtypes.NewQueryClient(conn),
		tx:      tx.NewServiceClient(conn),
		bank:    banktypes.NewQueryClient(conn),
		gravity: gravityypes.NewQueryClient(conn),

		ctx:    ctx,
		cancel: cancel,
	}

	return client, nil
}

func (c *Client) String() string {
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

func (c *Client) CheckTransaction(ctx context.Context, trackedTx *chain.TrackedTx) error {
	// 查询交易
	resp, err := c.tx.GetTx(ctx, &tx.GetTxRequest{
		Hash: trackedTx.Hash,
	})
	if err != nil {
		// 交易未找到，可能还未上链
		trackedTx.Success = false
		trackedTx.Error = fmt.Errorf("transaction not found: %w", err)
		return err
	}

	// 检查交易结果
	if resp.TxResponse == nil {
		trackedTx.Success = false
		trackedTx.Error = fmt.Errorf("transaction response is nil")
		return trackedTx.Error
	}

	// Code == 0 表示交易成功
	if resp.TxResponse.Code == 0 {
		trackedTx.Success = true
		trackedTx.Error = nil
		return nil
	}

	// 交易失败
	trackedTx.Success = false
	trackedTx.Error = fmt.Errorf("transaction failed with code %d: %s",
		resp.TxResponse.Code, resp.TxResponse.RawLog)
	return trackedTx.Error
}
