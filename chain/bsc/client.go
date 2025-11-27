package bsc

import (
	"context"
	"fmt"
	"math/big"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/errors"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/utils"
)

var BlockTime = 3 * time.Second // BSC 平均出块时间

var _ chain.Client = (*Client)(nil)

// BSC 客户端
type Client struct {
	name     string
	network  string
	chainID  *big.Int
	rpcuri   string
	client   *ethclient.Client
	contract *Contract
	timeout  time.Duration
	logger   *log.Logger

	currentHeight   atomic.Uint64
	currentGasPrice atomic.Uint64
	maxGasPrice     uint64 // GasPrice上限（wei）, 0表示不设上限

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// 创建新的 BSC 客户端实例
func NewClient(
	name string,
	network string,
	chainID *big.Int,
	rpcuri string,
	contractAddr string,
	maxGasPrice uint64,
	timeout time.Duration,
) *Client {
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &Client{
		name:        name,
		network:     network,
		chainID:     chainID,
		rpcuri:      rpcuri,
		contract:    NewContract(contractAddr, BridgeABI),
		timeout:     timeout,
		maxGasPrice: maxGasPrice,
		logger:      log.WithComponent(fmt.Sprintf("bsc-client(%s)", name)),
	}
}

// SetMaxGasPrice 设置 Gas Price 上限（wei）
func (c *Client) SetMaxGasPrice(maxGasPrice *big.Int) {
	if maxGasPrice != nil && maxGasPrice.IsUint64() {
		c.maxGasPrice = maxGasPrice.Uint64()
		c.logger.Debug("Max gas price set", map[string]any{
			"maxGasPrice": maxGasPrice.String(),
		})
	}
}

// Init 初始化客户端
func (c *Client) Init() error {
	c.logger.Debug("BSC client Initializing", map[string]any{
		"name": c.Name(),
	})

	c.ctx, c.cancel = context.WithCancel(context.Background())

	// 连接 BSC 节点
	client, err := ethclient.Dial(c.rpcuri)
	if err != nil {
		return fmt.Errorf("failed to dial client: %w", err)
	}
	c.client = client

	// 启动监控循环
	if err := c.updateState(); err != nil {
		return fmt.Errorf("failed to update initial state: %w", err)
	}

	go c.updateLoop()

	c.logger.Debug("BSC client initialized", map[string]any{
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
	// 启动 Gas 价格更新循环
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()

		ticker := time.NewTicker(BlockTime)
		defer ticker.Stop()

		for {
			select {
			case <-c.ctx.Done():
				c.logger.Debug("Gas price updater stopped")
				return
			case <-ticker.C:
				if err := c.updateState(); err != nil {
					c.logger.Error("Failed to update gas price", map[string]any{"error": err.Error()})
				}
			}
		}
	}()
}

// updateState 从节点获取最新的状态信息
func (c *Client) updateState() error {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	// 获取最新区块高度
	header, err := c.client.HeaderByNumber(ctx, nil)
	if err != nil {
		c.logger.Warn("Failed to update latest height", map[string]any{"error": err.Error()})
		return fmt.Errorf("failed to update latest height: %w", err)
	}
	height := header.Number.Uint64()
	c.currentHeight.Store(height)
	c.logger.Debug("Update latest block height", map[string]any{"height": fmt.Sprintf("%v", height)})

	// 获取最新 Gas 价格
	gasPrice, err := c.client.SuggestGasPrice(ctx)
	if err != nil {
		c.logger.Warn("Failed to update gas price", map[string]any{"error": err.Error()})
		return fmt.Errorf("failed to update gas price: %w", err)
	}

	// 应用 Gas Price 上限
	maxGasPrice := new(big.Int).SetUint64(c.maxGasPrice)
	if maxGasPrice.Cmp(big.NewInt(0)) > 0 && gasPrice.Cmp(maxGasPrice) > 0 {
		gasPrice = maxGasPrice
	}
	c.currentGasPrice.Store(gasPrice.Uint64())
	c.logger.Debug("Update gas price", map[string]any{"gasPrice": gasPrice.String()})

	return nil
}

// Close 关闭并退出客户端
func (c *Client) Close() error {
	c.logger.Debug("BSC client Closing", map[string]any{
		"name": c.Name(),
	})

	if c.cancel != nil {
		c.cancel()
	}
	c.wg.Wait()

	// 关闭以太坊客户端连接
	// 注意：该close方法存在并发风险
	c.client.Close()

	c.logger.Debug("BSC client closed", map[string]any{
		"name": c.Name(),
	})
	return nil
}

// LatestHeight 获取最新区块高度
func (c *Client) LatestHeight() uint64 {
	return c.currentHeight.Load()
}

// GasPrice 获取gas价格
func (c *Client) GasPrice() uint64 {
	return c.currentGasPrice.Load()
}

// GetBalance 获取地址余额
func (c *Client) GetBalance(address string) (*big.Int, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	return c.client.BalanceAt(ctx, common.HexToAddress(address), nil)
}

// GetNonce 获取地址的nonce
func (c *Client) GetNonce(address string) (uint64, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	return c.client.PendingNonceAt(ctx, common.HexToAddress(address))
}

// EstimateGas 预估交易gas
func (c *Client) EstimateGas(from, to common.Address, data []byte) (uint64, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	msg := ethereum.CallMsg{
		From: from,
		To:   &to,
		Data: data,
	}

	return c.client.EstimateGas(ctx, msg)
}

// BuildTx 构建交易
func (c *Client) BuildTx(from, to common.Address, nonce uint64, data []byte) (*ethtypes.Transaction, error) {
	// 包装模拟执行
	simulateTx := func() (uint64, error) {
		return c.EstimateGas(from, to, data)
	}

	// 重试模拟执行
	// TODO: 错误判断逻辑属于业务层面，需要拆分签名和交易发送逻辑
	gas, err := utils.ConditionRetry(
		3,
		BlockTime+1*time.Second,
		simulateTx,
		errors.AssetEventNonceTooHeight,
	)
	if err != nil {
		return nil, fmt.Errorf("transaction simulation failed: %w", err)
	}

	return ethtypes.NewTx(&ethtypes.LegacyTx{
		Nonce:    nonce,
		GasPrice: new(big.Int).SetUint64(c.GasPrice()),
		Gas:      uint64(float64(gas) * 1.5), // 1.5倍gas
		To:       &to,
		Data:     data,
	}), nil
}

// SendTx 发送交易
func (c *Client) SendTx(tx *ethtypes.Transaction, sign signer.ETHSigner) error {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	signedTx, err := sign.SignEthTx(ctx, tx, c.chainID)
	if err != nil {
		return fmt.Errorf("failed to sign transaction: %w", err)
	}

	err = c.client.SendTransaction(ctx, signedTx)
	if err != nil {
		return fmt.Errorf("failed to send transaction: %w", err)
	}

	c.logger.Debug("Transaction sent", map[string]any{
		"txHash":  signedTx.Hash().Hex(),
		"address": sign.EthAddress().Hex(),
		"nonce":   tx.Nonce(),
	})

	return nil
}

// WaitTransactionReceipt 等待交易上链并返回回执
func (c *Client) WaitTransactionReceipt(txHash common.Hash, timeout time.Duration) (*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(c.ctx, timeout)
	defer cancel()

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
func (c *Client) CheckTransaction(trackedTx *chain.TrackedTx, timeout time.Duration) error {
	txHash := common.HexToHash(trackedTx.Hash)
	receipt, err := c.WaitTransactionReceipt(txHash, timeout)
	if err != nil {
		return fmt.Errorf("failed to get transaction receipt: %w", err)
	}

	if receipt.Status == types.ReceiptStatusSuccessful {
		trackedTx.Success = true
	}

	return nil
}

// HandleTxError 处理非业务问题导致的交易错误
func (c *Client) HandleTxError(err error) error {
	// 处理跨链nonce过高错误
	// 原因1：预估交易时，交易池中存在未确认交易，导致nonce过高
	// 原因2: 本地缓存的区块高度过高，导致nonce过高 （监听器预估交易成功并更新了本地块高缓存，但是交易在实际执行时失败）
	// TODO: 待确定是否可以通用
	if errors.AssetEventNonceTooHeight(err) {
		c.logger.Warn("Transaction failed due to nonce too high, clearing local height cache", map[string]any{})
		os.Remove(CachePath) // 删除本地块高缓存
	}

	return err
}
