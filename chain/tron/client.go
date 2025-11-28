package tron

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/ethclient"
	tronaddr "github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/api"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/errors"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer"
)

var BlockTime = 3 * time.Second // TRON 平均出块时间

var _ chain.Client = (*Client)(nil)

// Client TRON 链客户端
type Client struct {
	name          string
	network       string
	chainID       *big.Int
	rpcuri        string
	grpcuri       string
	currentHeight atomic.Uint64

	grpcConn   *grpc.ClientConn
	grpcClient api.WalletClient
	rpcClient  *ethclient.Client // 用于事件订阅(兼容以太坊事件过滤接口)

	contract *Contract
	timeout  time.Duration

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	logger *log.Logger
}

// NewClient 创建新的 Tron 客户端实例
func NewClient(
	name string,
	network string,
	chainID *big.Int,
	rpcuri string,
	grpcuri string,
	contractAddr string,
	timeout time.Duration,
) *Client {
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &Client{
		name:     name,
		network:  network,
		chainID:  chainID,
		rpcuri:   rpcuri,
		grpcuri:  grpcuri,
		contract: NewContract(contractAddr, DefaultContractABI),
		timeout:  timeout,
		logger:   log.WithComponent(fmt.Sprintf("tron-client(%s)", name)),
	}
}

// Init 初始化客户端
func (c *Client) Init() error {
	c.logger.Debug("Tron client Initializing", map[string]any{
		"name": c.Name(),
	})
	c.ctx, c.cancel = context.WithCancel(context.Background())

	// 创建rpc客户端
	client, err := ethclient.Dial(c.rpcuri)
	if err != nil {
		return fmt.Errorf("failed to dial client: %w", err)
	}
	c.rpcClient = client

	// 创建grpc客户端
	grpcConn, err := common.NewGrpcClient(c.grpcuri, c.timeout)
	if err != nil {
		return fmt.Errorf("failed to dial tron node: %w", err)
	}
	c.grpcConn = grpcConn
	c.grpcClient = api.NewWalletClient(grpcConn)

	// 启动监控循环
	if err := c.updateState(); err != nil {
		return fmt.Errorf("failed to update state: %w", err)
	}
	go c.updateLoop()

	c.logger.Info("Tron client initialized", map[string]any{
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
				c.logger.Info("Block height updater stopped")
				return
			case <-ticker.C:
				if err := c.updateState(); err != nil {
					c.logger.Error("Failed to update block height", map[string]any{"error": err.Error()})
				}
			}
		}
	}()
}

// updateState 从节点获取最新的状态信息
func (c *Client) updateState() error {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	block, err := c.grpcClient.GetNowBlock2(ctx, &api.EmptyMessage{})
	if err != nil {
		c.logger.Warn("Failed to update latest height", map[string]any{"error": err.Error()})
		return fmt.Errorf("failed to get latest block: %w", err)
	}

	height := uint64(block.GetBlockHeader().GetRawData().GetNumber())
	c.currentHeight.Store(height)

	c.logger.Debug("Update latest block height", map[string]any{"height": fmt.Sprintf("%v", height)})

	return nil
}

// Close 关闭并退出客户端
func (c *Client) Close() error {
	c.logger.Debug("Tron client Closing", map[string]any{
		"name": c.Name(),
	})

	if c.cancel != nil {
		c.cancel()
	}
	c.wg.Wait() // 等待所有协程退出

	if err := c.grpcConn.Close(); err != nil {
		return fmt.Errorf("failed to close gRPC connection: %w", err)
	}

	c.logger.Info("Tron client closed", map[string]any{
		"name": c.Name(),
	})
	return nil
}

// LatestHeight 获取最新区块高度（从缓存）
func (c *Client) LatestHeight() uint64 {
	return c.currentHeight.Load()
}

// GetBalance 获取账户余额
func (c *Client) GetBalance(addr tronaddr.Address) (*big.Int, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	account, err := c.grpcClient.GetAccount(ctx, &core.Account{Address: addr.Bytes()})
	if err != nil {
		return nil, fmt.Errorf("failed to get account: %w", err)
	}

	return big.NewInt(account.GetBalance()), nil
}

// GetAccountResource 获取账户资源
func (c *Client) GetAccountResource(addr tronaddr.Address) (*api.AccountResourceMessage, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	return c.grpcClient.GetAccountResource(ctx, &core.Account{Address: addr.Bytes()})
}

// GetLastRelayerSetNonce 获取合约中的lastRelayerSetNonce值
func (c *Client) GetLastRelayerSetNonce() (*big.Int, error) {
	// 构造调用数据
	data, err := c.contract.ABI.Pack("state_lastRelayerSetNonce")
	if err != nil {
		return nil, fmt.Errorf("failed to pack call data: %w", err)
	}

	// 触发常量合约调用
	from := tronaddr.Address{} // 常量调用不需要from地址
	contractAddr, err := tronaddr.Base58ToAddress(c.contract.Address)
	if err != nil {
		return nil, fmt.Errorf("failed to decode contract address: %w", err)
	}

	result, err := c.TriggerConstantContract(from, contractAddr, data)
	if err != nil {
		return nil, fmt.Errorf("failed to trigger constant contract: %w", err)
	}

	if result.Result == nil || !result.Result.Result {
		msg := "unknown error"
		if result.Result != nil {
			msg = string(result.Result.GetMessage())
		}
		return nil, fmt.Errorf("constant contract call failed: %s", msg)
	}

	// 检查合约执行结果
	if len(result.ConstantResult) == 0 {
		return nil, fmt.Errorf("no constant result returned")
	}

	// 解包结果
	var nonce *big.Int
	err = c.contract.ABI.UnpackIntoInterface(&nonce, "state_lastRelayerSetNonce", result.ConstantResult[0])
	if err != nil {
		return nil, fmt.Errorf("failed to unpack result: %w", err)
	}

	return nonce, nil
}

// TriggerConstantContract 触发常量合约
func (c *Client) TriggerConstantContract(
	from tronaddr.Address,
	contract tronaddr.Address,
	data []byte,
) (*api.TransactionExtention, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	tx := &core.TriggerSmartContract{
		OwnerAddress:    from.Bytes(),
		ContractAddress: contract.Bytes(),
		Data:            data,
	}
	return c.grpcClient.TriggerConstantContract(ctx, tx)
}

// TriggerContract 触发合约
func (c *Client) TriggerContract(
	from tronaddr.Address,
	contract tronaddr.Address,
	data []byte,
) (*api.TransactionExtention, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	tx := &core.TriggerSmartContract{
		OwnerAddress:    from.Bytes(),
		ContractAddress: contract.Bytes(),
		Data:            data,
	}
	return c.grpcClient.TriggerContract(ctx, tx)
}

// BuildTx 构建未签名的交易
func (c *Client) BuildTx(from tronaddr.Address, data []byte) (*api.TransactionExtention, error) {
	contractAddr, err := tronaddr.Base58ToAddress(c.contract.Address)
	if err != nil {
		return nil, fmt.Errorf("failed to decode contract address: %w", err)
	}

	// 包装模拟执行
	simulateTx := func() (*api.TransactionExtention, error) {
		return c.TriggerConstantContract(from, contractAddr, data)
	}

	// 重试模拟执行
	// TODO: 错误判断逻辑属于业务层面，需要拆分签名和交易发送逻辑
	constantResult, err := common.ConditionRetry(
		3,
		BlockTime+1*time.Second,
		simulateTx,
		errors.AssetEventNonceTooHeight,
	)
	if err != nil {
		return nil, fmt.Errorf("transaction simulation failed: %w", err)
	}
	result := string(constantResult.Result.GetMessage())

	// 检查执行请求结果
	if constantResult.Result == nil || !constantResult.Result.Result {
		return nil, fmt.Errorf("contract call failed: %s", result)
	}

	// 检查合约执行结果
	if result == "REVERT opcode executed" {
		var reason string
		if len(constantResult.ConstantResult) > 0 && len(constantResult.ConstantResult[0]) > 0 {
			if unpacked, err := abi.UnpackRevert(constantResult.ConstantResult[0]); err == nil && unpacked != "" {
				reason = unpacked
			} else {
				reason = "0x" + hex.EncodeToString(constantResult.ConstantResult[0]) // 无法解析，显示原始hex
			}
		} else {
			reason = "unknown error"
		}
		return nil, fmt.Errorf("contract call reverted: %s", reason)
	}

	// 创建交易体
	txExt, err := c.TriggerContract(from, contractAddr, data)
	if err != nil {
		return nil, fmt.Errorf("failed to trigger contract: %w", err)
	}

	if txExt.Result == nil || !txExt.Result.Result {
		msg := "unknown error"
		if txExt.Result != nil {
			msg = string(txExt.Result.GetMessage())
		}
		return nil, fmt.Errorf("trigger contract failed: %s", msg)
	}

	// 设置 fee limit
	if txExt.Transaction != nil && txExt.Transaction.RawData != nil {
		txExt.Transaction.RawData.FeeLimit = feeLimits["submitBatch"]
	}

	return txExt, nil
}

// SendTx 签名并发送交易
func (c *Client) SendTx(txExt *api.TransactionExtention, sign signer.TronSigner) (string, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	// 签名交易
	signedTx, err := sign.SignTronTx(ctx, txExt.Transaction)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// 广播交易
	result, err := c.grpcClient.BroadcastTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to broadcast transaction: %w", err)
	}
	if !result.Result {
		return "", fmt.Errorf("broadcast failed: %s", string(result.Message))
	}

	// 计算交易哈希（无法使用txExt.Txid）
	txData, err := proto.Marshal(signedTx.GetRawData())
	if err != nil {
		return "", fmt.Errorf("failed to marshal raw data: %w", err)
	}
	txHash := sha256.Sum256(txData)

	c.logger.Debug("Transaction sent", map[string]any{
		"txHash": hex.EncodeToString(txHash[:]),
	})

	return hex.EncodeToString(txHash[:]), nil
}

// WaitTransactionInfo 等待交易上链并返回回执
func (c *Client) WaitTransactionInfo(txHash string, timeout time.Duration) (*core.TransactionInfo, error) {
	ctx, cancel := context.WithTimeout(c.ctx, timeout)
	defer cancel()

	hash, err := hex.DecodeString(txHash)
	if err != nil {
		return nil, fmt.Errorf("failed to decode transaction hash: %w", err)
	}

	for {
		// 查询交易信息
		transactionInfo, err := c.grpcClient.GetTransactionInfoById(ctx, &api.BytesMessage{Value: hash})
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
		return fmt.Errorf("failed to get transaction receipt: %w", err)
	}

	if txInfo.Receipt != nil && txInfo.Receipt.Result == core.Transaction_Result_SUCCESS {
		trackedTx.Success = true
	}

	return nil
}

// HandleTxError 处理非业务问题导致的交易错误
func (c *Client) HandleTxError(err error) error {
	// 处理跨链nonce过高错误
	// 原因1：预估交易时，交易池中存在未确认交易，导致nonce过高
	// 原因2: 本地缓存的区块高度过高，导致nonce过高 （监听器预估交易成功并更新了本地块高缓存，但是交易在实际执行时失败）
	// if errors.AssetEventNonceTooHeight(err) {
	// 	c.logger.Warn("Transaction failed due to nonce too high, clearing local height cache", map[string]any{})
	// 	os.Remove(CachePath) // 删除本地块高缓存
	// }

	return err
}
