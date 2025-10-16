package tron

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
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
	latestHeight int64
	// TODO: 增加确定落链块高

	chainID         *big.Int
	rpcURI          string
	contractAddress string // TODO：base58 或 hex？
	contractABI     abi.ABI
	topics          []string
	signer          signer.TronSigner

	client  *client.GrpcClient
	timeout time.Duration

	trxThreshold    *big.Int // 最小TRX余额预留
	energyThreshold int64    // 最小能量预留
	// energyAlertThreshold float64  // 能量使用率告警阈值

	logger  *log.Logger
	cancel  context.CancelFunc // 控制client的协程
	errChan chan error
}

// 创建新的 Tron 客户端实例
func NewClient(chainID *big.Int, rpcURI, contractAddress, contractABI string, tronSigner signer.TronSigner, timeount time.Duration) (*Client, error) {
	cli := client.NewGrpcClient(rpcURI)
	cli.SetTimeout(timeount) // TODO: 移动到opts中
	// TODO：设置更多opts
	err := cli.Start(grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}

	// 解析合约 ABI
	parsedABI, err := abi.JSON(strings.NewReader(contractABI))
	if err != nil {
		cli.Stop()
		return nil, err
	}

	return &Client{
		chainID:         chainID,
		rpcURI:          rpcURI,
		contractAddress: contractAddress,
		contractABI:     parsedABI,
		signer:          tronSigner,

		client:  cli,
		timeout: timeount,

		logger: log.WithComponent("tron-client"),
	}, nil
}

// Check 检查客户端基本信息
func (c *Client) Check() error {
	balance, err := c.GetBalance(c.signer.TronAddress())
	if err != nil {
		return err
	}
	if balance.Cmp(c.trxThreshold) < 0 {
		c.logger.Warn("Low TRX balance", map[string]any{
			"address":  c.signer.TronAddress(),
			"required": c.trxThreshold.String(),
			"balance":  balance.String(),
		})
	}

	return nil
}

// LatestHeight 返回最新区块高度
func (c *Client) LatestHeight() *big.Int {
	return big.NewInt(int64(c.latestHeight))
}

// 跟踪最新区块高度
func (c *Client) TrackHeight() error {
	c.logger.Debug("Starting to track latest block height")

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel

	go func() {
		// TODO: 增加追块逻辑
		ticker := time.NewTicker(3 * time.Second) // 波场出块时间约3秒
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				c.logger.Debug("Stopping block height tracking")
				return
			case <-ticker.C:
				block, err := c.client.GetBlockByNum(c.latestHeight)
				if err != nil {
					// TODO：区块不存在，可能是还在mint，但也可能是其他原因
					if err != c.client.ErrBlockNotFound {
						c.logger.Error("Failed to get latest block height", map[string]any{
							"error": err,
						})
					}
					continue
				}
				if err := c.ParseBlock(block); err != nil {
					c.logger.Error("Failed to parse block", map[string]any{
						"block": c.GetHeight(block),
						"error": err,
					})
					c.errChan <- fmt.Errorf("failed to parse block: %w", err)
				}
				c.latestHeight += 1
			}
		}
	}()

	return nil
}

func (c *Client) ParseBlock(block *api.BlockExtention) error {
	for _, tx := range block.Transactions {
		if err := c.ParseTransaction(tx); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) ParseTransaction(tx *api.TransactionExtention) error {
	for _, log := range tx.GetLogs() {
		if err := c.ParseLog(log); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) ParseLog(txLog *core.TransactionInfo_Log) error {
	logAddr := common.BytesToAddress(txLog.Address).Hex()

	// 只处理目标合约地址的日志
	if strings.EqualFold(logAddr, c.contractAddress) {
		return nil
	}

	// 解析事件
	topic := common.BytesToHash(txLog.Topics[0])
	var msg any
	switch topic {
	case InMsgSignature:
		msg := &InMsg{
			Nonce:    new(big.Int).SetBytes(log.Data), // TODO: 解析实际数据
			TxHash:   hex.EncodeToString(log.TxId),
			Sender:   common.BytesToAddress(log.Topics[1][12:]).Hex(),
			Receiver: common.BytesToAddress(log.Topics[2][12:]).Hex(),
			Amount:   new(big.Int).SetBytes(log.Data).String(), // TODO: 解析实际数据
		}
	}
	// 发送到消息通道
	c.msgChan <- msg
	return nil
}

// GetLatestHeight获取最新区块高度
func (c *Client) GetLatestHeight() (*big.Int, error) {
	block, err := c.client.GetNowBlock()
	if err != nil {
		return nil, err
	}
	return big.NewInt(block.GetBlockHeader().GetRawData().GetNumber()), nil
}

// 获取账户信息
func (c *Client) GetAccount(addr string) (*core.Account, error) {
	account, err := c.client.GetAccount(addr)
	if err != nil {
		return nil, err
	}
	return account, nil
}

// 获取账户资源（能量和带宽）
func (c *Client) GetAccountResource(addr string) (*api.AccountResourceMessage, error) {
	return c.client.GetAccountResource(addr)
}

// 获取账户余额（TRX）
func (c *Client) GetBalance(addr string) (*big.Int, error) {
	account, err := c.GetAccount(addr)
	if err != nil {
		return nil, err
	}
	return big.NewInt(account.GetBalance()), nil
}

// WaitTransactionReceipt等待交易上链并返回回执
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

// CallContract调用合约查询方法
func (c *Client) CallContract(ctx context.Context, methodName string, args ...interface{}) ([]interface{}, error) {
	// 构造查询信息
	data, err := c.contractABI.Pack(methodName, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to pack arguments: %w", err)
	}
	fromAddr, err := address.Base58ToAddress(c.signer.TronAddress())
	if err != nil {
		return nil, fmt.Errorf("invalid from address: %w", err)
	}
	contractAddr, err := address.Base58ToAddress(c.contractAddress)
	if err != nil {
		return nil, fmt.Errorf("invalid contract address: %w", err)
	}
	contractCall := &core.TriggerSmartContract{
		OwnerAddress:    fromAddr.Bytes(),
		ContractAddress: contractAddr.Bytes(),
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

// 发送交易调用合约
func (c *Client) SendTransaction(methodName string, args ...interface{}) (string, error) {
	// 编码函数调用数据
	data, err := c.contractABI.Pack(methodName, args...)
	if err != nil {
		return "", fmt.Errorf("failed to pack method arguments: %w", err)
	}

	// 方案：直接构建 TriggerSmartContract 然后调用内部的 triggerContract
	fromAddr, err := address.Base58ToAddress(c.signer.TronAddress())
	if err != nil {
		return "", fmt.Errorf("invalid from address: %w", err)
	}

	contractAddr, err := address.Base58ToAddress(c.contractAddress)
	if err != nil {
		return "", fmt.Errorf("invalid contract address: %w", err)
	}

	contractCall := &core.TriggerSmartContract{
		OwnerAddress:    fromAddr.Bytes(),
		ContractAddress: contractAddr.Bytes(),
		Data:            data,
		CallValue:       0, // 不发送 TRX
	}

	// 使用 triggerContract 的内部逻辑
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	// 调用 gRPC TriggerContract
	txExt, err := c.client.Client.TriggerContract(ctx, contractCall)
	if err != nil {
		return "", fmt.Errorf("failed to trigger contract: %w", err)
	}

	// 检查结果
	if txExt.Result == nil || !txExt.Result.Result {
		return "", fmt.Errorf("trigger contract failed: %s", string(txExt.Result.GetMessage()))
	}

	// 获取交易
	tx := txExt.Transaction
	if tx == nil {
		return "", fmt.Errorf("transaction is nil")
	}

	// 设置交易参数
	if tx.RawData != nil {
		tx.RawData.FeeLimit = 100_000_000 // 100 TRX 作为手续费上限
	}

	// 签名交易
	tx, err = c.signer.SignTronTx(ctx, tx)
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

// Start 启动客户端
func (c *Client) Start() error {
	// 启动区块高度跟踪
	return c.TrackHeight()
}

// Stop 停止客户端
func (c *Client) Stop() error {
	if c.cancel != nil {
		c.cancel()
	}
	if c.client != nil {
		c.client.Stop()
	}
	c.logger.Info("Tron client stopped")
	return nil
}
