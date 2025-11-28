package meta

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"

	rpcclient "github.com/cometbft/cometbft/rpc/client/http"
	"github.com/cosmos/cosmos-sdk/client/grpc/tmservice"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"

	"github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	gravitypes "github.com/st-chain/me-hub/x/gravity/types"

	"github.com/cosmos/gogoproto/proto"
	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/errors"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer"
)

var (
	DefaultDenom = "umec"
	BlockTime    = 5 * time.Second // Meta 平均出块时间
)

var _ chain.Client = (*Client)(nil)

type Client struct {
	bridgeInfo     *BridgeInfo
	name           string
	network        string
	chainID        string
	rpcuri         string
	grpcuri        string
	currentHeight  atomic.Uint64
	pendingTxCount atomic.Int32
	timeout        time.Duration
	logger         *log.Logger

	rpcClient *rpcclient.HTTP
	grpcConn  *grpc.ClientConn

	gravity gravitypes.QueryClient
	tm      tmservice.ServiceClient
	auth    authtypes.QueryClient
	tx      tx.ServiceClient
	bank    banktypes.QueryClient

	insimulateTime time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewClient 创建 Meta 链客户端
func NewClient(
	bridgeInfo *BridgeInfo,
	name,
	network,
	chainID,
	grpcURI,
	rpcURI string,
	timeout time.Duration,
) *Client {
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	client := &Client{
		bridgeInfo: bridgeInfo,
		name:       name,
		network:    network,
		chainID:    chainID,
		rpcuri:     rpcURI,
		grpcuri:    grpcURI,
		timeout:    timeout,
		logger:     log.WithComponent(fmt.Sprintf("meta-client(%s)", name)),
	}

	return client
}

// Init 初始化客户端
func (c *Client) Init() error {
	c.logger.Debug("Meta client Initializing", map[string]any{
		"name": c.Name(),
	})
	c.ctx, c.cancel = context.WithCancel(context.Background())

	// 创建RPC客户端
	rpcClient, err := rpcclient.New(c.rpcuri, "/websocket")
	if err != nil {
		c.logger.Error("Failed to create RPC client", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("failed to create RPC client: %w", err)
	}
	err = rpcClient.Start()
	if err != nil {
		c.logger.Error("Failed to start RPC client", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("failed to start RPC client: %w", err)
	}
	c.rpcClient = rpcClient

	// 创建gRPC客户端
	grpcConn, err := common.NewGrpcClient(c.grpcuri, c.timeout)
	if err != nil {
		return fmt.Errorf("failed to create gRPC connection: %w", err)
	}
	c.grpcConn = grpcConn
	c.gravity = gravitypes.NewQueryClient(grpcConn)
	c.tm = tmservice.NewServiceClient(grpcConn)
	c.auth = authtypes.NewQueryClient(grpcConn)
	c.tx = tx.NewServiceClient(grpcConn)
	c.bank = banktypes.NewQueryClient(grpcConn)

	// 启动监控循环
	if err := c.updateState(); err != nil {
		return fmt.Errorf("failed to update state: %w", err)
	}
	go c.updateLoop()

	c.logger.Info("Meta client initialized", map[string]any{
		"name": c.Name(),
	})
	return nil
}

// Name 返回客户端名称
func (c *Client) Name() string {
	return c.name
}

// updateLoop 启动更新循环
// 重要：用于支持节点区块落后自动报警/更新
func (c *Client) updateLoop() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()

		ticker := time.NewTicker(BlockTime * 5)
		defer ticker.Stop()

		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ticker.C:
				if err := c.updateState(); err != nil {
					c.logger.Warn("failed to update client state", map[string]any{
						"client": c.Name(),
						"error":  err.Error(),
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

	// 更新最新区块高度
	heightRes, err := c.tm.GetLatestBlock(ctx, &tmservice.GetLatestBlockRequest{})
	if err != nil {
		return fmt.Errorf("failed to get latest block: %w", err)
	}
	height := uint64(heightRes.SdkBlock.Header.Height)
	c.currentHeight.Store(height)
	c.logger.Debug("Update latest block height", map[string]any{"height": fmt.Sprintf("%v", height)})

	// 更新节点交易池统计信息
	txCount, err := c.PendingTxCount()
	if err != nil {
		return fmt.Errorf("failed to get pending tx count: %w", err)
	}
	c.pendingTxCount.Store(int32(txCount))
	c.logger.Debug("Update pending tx count", map[string]any{"count": txCount})

	return nil
}

// Close 关闭并退出客户端
func (c *Client) Close() error {
	c.logger.Debug("Meta client Closing", map[string]any{
		"name": c.Name(),
	})
	if c.cancel != nil {
		c.cancel()
	}
	c.wg.Wait()

	// 关闭gRPC连接
	if err := c.grpcConn.Close(); err != nil {
		return fmt.Errorf("failed to close gRPC connection: %w", err)
	}

	c.logger.Info("Meta client Closed", map[string]any{
		"name": c.Name(),
	})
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

// SimulateTx 模拟交易执行
func (c *Client) SimulateTx(txBytes []byte) error {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	req := &tx.SimulateRequest{
		TxBytes: txBytes,
	}

	_, err := c.tx.Simulate(ctx, req)
	if err != nil {
		return fmt.Errorf("simulation failed: %w", err)
	}

	return nil
}

// BuildTx 构建交易
func (c *Client) BuildTx(
	pubkey cryptotypes.PubKey,
	accNumber, sequence uint64,
	msgs []cosmostypes.Msg,
) (*tx.SignDoc, error) {
	// 构建消息
	msgAnys := make([]*codectypes.Any, 0)
	for i := 0; i < len(msgs); i++ {
		msgAny, err := codectypes.NewAnyWithValue(msgs[i])
		if err != nil {
			return nil, fmt.Errorf("failed to encode message: %w", err)
		}
		msgAnys = append(msgAnys, msgAny)
	}

	// 构建 TxBody
	txBody := &tx.TxBody{
		Messages: msgAnys,
	}
	bodyBytes, err := proto.Marshal(txBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal TxBody: %w", err)
	}

	// 构建 AuthInfo
	pubAny, err := codectypes.NewAnyWithValue(pubkey)
	if err != nil {
		return nil, fmt.Errorf("failed to encode pubkey: %w", err)
	}

	authInfo := &tx.AuthInfo{
		SignerInfos: []*tx.SignerInfo{
			{
				PublicKey: pubAny,
				ModeInfo: &tx.ModeInfo{
					Sum: &tx.ModeInfo_Single_{
						Single: &tx.ModeInfo_Single{Mode: signing.SignMode_SIGN_MODE_DIRECT},
					},
				},
				Sequence: sequence,
			},
		},
		Fee: &tx.Fee{
			Amount:   cosmostypes.NewCoins(cosmostypes.NewInt64Coin("umec", 50000)),
			GasLimit: 500000,
		},
	}

	authInfoBytes, err := proto.Marshal(authInfo)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal AuthInfo: %w", err)
	}

	return &tx.SignDoc{
		BodyBytes:     bodyBytes,
		AuthInfoBytes: authInfoBytes,
		ChainId:       c.chainID,
		AccountNumber: accNumber,
	}, nil
}

// SendTx 发送交易
func (c *Client) SendTx(signDoc *tx.SignDoc, sign signer.CosethSigner) (string, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	signature, err := sign.SignCosethTx(ctx, signDoc)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	txRaw := &tx.TxRaw{
		BodyBytes:     signDoc.BodyBytes,
		AuthInfoBytes: signDoc.AuthInfoBytes,
		Signatures:    [][]byte{signature},
	}

	txBytes, err := txRaw.Marshal()
	if err != nil {
		return "", fmt.Errorf("failed to marshal signed transaction: %w", err)
	}

	// 模拟交易
	// 重要: 仅在节点累计数量小于阈值时（节点低负载）进行交易预执行，并减少对节点性能影响
	// 重要：存在未确认交易时，预执行会抛出跨链nonce未连续的错误，合理跳过预执行可以降低报错频率
	if c.pendingTxCount.Load() <= 0 || time.Since(c.insimulateTime) > BlockTime {
		// 包装模拟执行
		simulateTx := func() (any, error) {
			return nil, c.SimulateTx(txBytes)
		}

		// 重试模拟执行
		// TODO: 错误判断逻辑属于业务层面，需要拆分签名和交易发送逻辑
		if _, err := common.ConditionRetry(
			3,
			BlockTime+1*time.Second,
			simulateTx,
			errors.AssetEventNonceTooHeight,
		); err != nil {
			if errors.AssetEventNonceTooHeight(err) {
				c.logger.Warn("Transaction simulation failed due to nonce too high, skipping further simulations temporarily")
				c.insimulateTime = time.Now()
			}
			return "", fmt.Errorf("transaction simulation failed: %w", err)
		}
	}

	broadcastResp, err := c.tx.BroadcastTx(ctx, &tx.BroadcastTxRequest{
		TxBytes: txBytes,
		Mode:    tx.BroadcastMode_BROADCAST_MODE_SYNC,
	})
	if err != nil {
		return "", fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	if broadcastResp.TxResponse.Code != 0 {
		return "", fmt.Errorf("transaction failed with code %d: %s",
			broadcastResp.TxResponse.Code,
			broadcastResp.TxResponse.RawLog)
	}

	c.logger.Debug("Transaction sent", map[string]any{
		"txHash": broadcastResp.TxResponse.TxHash,
	})

	return broadcastResp.TxResponse.TxHash, nil
}

// PendingTxCount 查询节点上未确认的交易数量
// 注意：该接口仅返回节点整体的未确认交易数量，无法针对单个地址查询
// 注意：该接口仅统计MEM_POOL中的交易，无法统计已经进入提议区块的交易
func (c *Client) PendingTxCount() (int, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	resp, err := c.rpcClient.NumUnconfirmedTxs(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get unconfirmed txs: %w", err)
	}

	return resp.Total, nil
}

// WaitTransactionResponse 等待交易上链并返回回执
func (c *Client) WaitTransactionResponse(txHash string, timeout time.Duration) (*cosmostypes.TxResponse, error) {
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
		return fmt.Errorf("failed to get transaction receipt: %w", err)
	}

	if resp.Code == 0 {
		trackedTx.Success = true
	}

	return nil
}

// HandleTxError 处理非业务问题导致的交易错误
func (c *Client) HandleTxError(err error) error {
	// 处理跨链nonce过高错误（已经移动到每笔交易下单独处理）
	// 原因1：预估交易时，交易池中存在未确认交易，导致nonce过高
	// 原因2: 本地缓存的区块高度过高，导致nonce过高 （监听器预估交易成功并更新了本地块高缓存，但是交易在实际执行时失败）
	// if errors.AssetEventNonceTooHeight(err) {
	// 	c.logger.Warn("Transaction failed due to nonce too high, clearing local height cache", map[string]any{})
	// 	os.Remove(CachePath) // 删除本地块高缓存
	// }

	return err
}
