package tron

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/client"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/api"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

// getHeight从区块信息中获取高度
func getHeight(block *api.BlockExtention) int64 {
	return block.GetBlockHeader().GetRawData().GetNumber()
}

var _ relay.InEndpoint = (*Client)(nil)

// Tron 客户端
type Client struct {
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped atomic.Bool

	chainID         *big.Int
	rpcURI          string
	client          *client.GrpcClient
	contractAddress string
	contractABI     abi.ABI

	minBalance *big.Int // 最小TRX余额预留
	feeLimit   int64    // 交易手续费上限，单位为 SUN

	logger  *log.Logger
	timeout time.Duration
}

// NewClient 创建新的 Tron 客户端实例
func NewClient(
	chainID *big.Int,
	rpcURI,
	contractAddress string,
	contractABI abi.ABI,
	timeout time.Duration,
) *Client {
	ctx, cancel := context.WithCancel(context.Background())

	return &Client{
		ctx:             ctx,
		cancel:          cancel,
		chainID:         chainID,
		rpcURI:          rpcURI,
		contractAddress: contractAddress,
		contractABI:     contractABI,
		timeout:         timeout,
		logger:          log.WithComponent("tron-client"),
	}
}

// Connect 创建连接并初始化客户端
func (c *Client) Connect() error {
	// TODO：重构为底层client
	cli := client.NewGrpcClient(c.rpcURI)
	cli.SetTimeout(c.timeout)
	err := cli.Start(grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	c.client = cli

	c.logger.Info("Connected to Tron node", map[string]any{
		"rpcURI": c.rpcURI,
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

	c.client.Stop()

	c.logger.Info("Tron client closed")
	return nil
}

// GetLatestHeight 获取最新区块高度
func (c *Client) GetLatestHeight() (*big.Int, error) {
	block, err := c.client.GetNowBlock()
	if err != nil {
		return nil, err
	}
	return big.NewInt(block.GetBlockHeader().GetRawData().GetNumber()), nil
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

// CallContract 调用合约查询方法
func (c *Client) CallContract(ctx context.Context, fromAddress address.Address, methodName string, args ...interface{}) ([]interface{}, error) {
	data, err := c.contractABI.Pack(methodName, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to pack arguments: %w", err)
	}
	contractAddress, err := address.Base58ToAddress(c.contractAddress)
	if err != nil {
		return nil, fmt.Errorf("invalid contract address: %w", err)
	}
	contractCall := &core.TriggerSmartContract{
		OwnerAddress:    fromAddress,
		ContractAddress: contractAddress,
		Data:            data,
	}
	// 查询合约
	result, err := c.client.Client.TriggerConstantContract(ctx, contractCall)
	if err != nil {
		return nil, fmt.Errorf("failed to trigger constant contract: %w", err)
	}
	if len(result.GetConstantResult()) == 0 {
		return nil, nil
	}
	// 解码返回结果
	return c.contractABI.Unpack(methodName, result.GetConstantResult()[0])
}

// TriggerContract 发送交易调用合约
func (c *Client) TriggerContract(ctx context.Context, signer signer.TronSigner, methodName string, args ...interface{}) (string, error) {
	// 构造交易信息
	data, err := c.contractABI.Pack(methodName, args...)
	if err != nil {
		return "", fmt.Errorf("failed to pack method arguments: %w", err)
	}
	contractAddress, err := address.Base58ToAddress(c.contractAddress)
	if err != nil {
		return "", fmt.Errorf("invalid contract address: %w", err)
	}
	contractCall := &core.TriggerSmartContract{
		OwnerAddress:    signer.TronAddress(),
		ContractAddress: contractAddress.Bytes(),
		Data:            data,
		CallValue:       0,
	}

	// 模拟执行并评估能量消耗
	txExt, err := c.client.Client.TriggerContract(ctx, contractCall)
	if err != nil {
		return "", fmt.Errorf("failed to trigger contract: %w", err)
	}
	if txExt.Result == nil || !txExt.Result.Result {
		return "", fmt.Errorf("trigger contract failed: %s", string(txExt.Result.GetMessage()))
	}

	// 设置交易参数
	if txExt.Transaction.RawData != nil {
		txExt.Transaction.RawData.FeeLimit = c.feeLimit
		// 无效：手动设置时间戳，确保交易的唯一性和顺序
		// txExt.Transaction.RawData.Timestamp = c.getTimeSquence()
	}

	// 签名交易
	tx, err := signer.SignTronTx(ctx, txExt.Transaction)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// 广播交易
	result, err := c.client.Broadcast(tx)
	if err != nil {
		return "", fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	if !result.Result {
		return "", fmt.Errorf("broadcast failed: %s", string(result.Message))
	}

	// 计算交易 ID
	txID := hex.EncodeToString(txExt.Txid)
	c.logger.Info("Transaction sent", map[string]any{
		"txID":   txID,
		"method": methodName,
	})

	return txID, nil
}

// WaitTransactionReceipt 等待交易上链并返回回执
func (c *Client) WaitTransactionReceipt(ctx context.Context, txHash string) (*core.TransactionInfo, error) {
	for {
		hashBytes, err := hex.DecodeString(txHash)
		if err != nil {
			return nil, err
		}

		// 查询交易信息
		transactionInfo, err := c.client.GetTransactionInfoByID(hex.EncodeToString(hashBytes))
		if err == nil && transactionInfo != nil {
			// 检查交易是否成功
			if transactionInfo.Receipt != nil && transactionInfo.Receipt.Result == core.Transaction_Result_SUCCESS {
				return transactionInfo, nil
			}
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second): // 波场出块时间约3秒
			// 继续轮询
		}
	}
}
