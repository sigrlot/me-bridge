package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"sync"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	cosmostx "github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/evmos/ethermint/crypto/ethsecp256k1"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	gogoproto "github.com/gogo/protobuf/proto"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer"
	"google.golang.org/protobuf/proto"
)

var (
	_ signer.Signer       = (*Client)(nil)
	_ signer.ETHSigner    = (*Client)(nil)
	_ signer.TronSigner   = (*Client)(nil)
	_ signer.CosmosSigner = (*Client)(nil)
	_ signer.CosethSigner = (*Client)(nil)
)

// Client IPC 签名客户端
type Client struct {
	socketPath string
	conn       net.Conn
	encoder    *json.Encoder
	decoder    *json.Decoder
	mu         sync.Mutex
	logger     log.Logger
}

// NewClient 创建新的 IPC 客户端
func NewClient(socketPath string) (*Client, error) {
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to socket %s: %w", socketPath, err)
	}

	return &Client{
		socketPath: socketPath,
		conn:       conn,
		encoder:    json.NewEncoder(conn),
		decoder:    json.NewDecoder(conn),
		logger:     *log.WithComponent("IPCClient"),
	}, nil
}

// Close 关闭客户端连接
func (c *Client) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// call 调用远程方法
func (c *Client) call(method string, params map[string]interface{}, response interface{}) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	request := map[string]interface{}{
		"method": method,
		"params": params,
	}

	if err := c.encoder.Encode(request); err != nil {
		return fmt.Errorf("failed to encode request: %w", err)
	}

	if err := c.decoder.Decode(response); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	return nil
}

/* 实现 Signer 接口 */

// SignData 使用远程签名器对数据进行签名
func (c *Client) SignData(ctx context.Context, data []byte) ([]byte, error) {
	var resp SignDataResponse
	if err := c.call("SignData", map[string]interface{}{
		"data": data,
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignData IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	return resp.Signature, nil
}

/* 实现 ETHSigner 接口 */

// EthAddress 获取以太坊地址
func (c *Client) EthAddress() common.Address {
	var resp GetAddressResponse
	if err := c.call("GetAddress", map[string]interface{}{
		"network": "eth",
	}, &resp); err != nil {
		c.logger.Error("failed to get eth address", map[string]any{"error": err.Error()})
		return common.Address{}
	}

	if resp.Error != "" {
		c.logger.Error("remote error getting eth address", map[string]any{"error": resp.Error})
		return common.Address{}
	}

	return common.HexToAddress(resp.Address)
}

// EthPublicKey 获取以太坊公钥
func (c *Client) EthPublicKey() []byte {
	var resp GetPublicKeyResponse
	if err := c.call("GetPublicKey", map[string]interface{}{
		"network": "eth",
	}, &resp); err != nil {
		c.logger.Error("failed to get eth public key", map[string]any{"error": err.Error()})
		return nil
	}

	if resp.Error != "" {
		c.logger.Error("remote error getting eth public key", map[string]any{"error": resp.Error})
		return nil
	}

	return resp.PublicKey
}

// SignEthTx 使用远程签名器对以太坊交易进行签名
func (c *Client) SignEthTx(ctx context.Context, tx *ethtypes.Transaction, chainID *big.Int) (*ethtypes.Transaction, error) {
	// 编码交易
	txData, err := rlp.EncodeToBytes(tx)
	if err != nil {
		return nil, fmt.Errorf("failed to encode transaction: %w", err)
	}

	var resp SignEthTxResponse
	if err := c.call("SignEthTx", map[string]interface{}{
		"tx_data":  txData,
		"chain_id": BigIntToString(chainID),
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignEthTx IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	// 解码已签名的交易
	var signedTx ethtypes.Transaction
	if err := rlp.DecodeBytes(resp.SignedTxData, &signedTx); err != nil {
		return nil, fmt.Errorf("failed to decode signed transaction: %w", err)
	}

	return &signedTx, nil
}

// SignEthData 使用远程签名器对以太坊数据进行签名
func (c *Client) SignEthData(ctx context.Context, data []byte) ([]byte, error) {
	var resp SignEthDataResponse
	if err := c.call("SignEthData", map[string]interface{}{
		"data": data,
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignEthData IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	return resp.Signature, nil
}

/* 实现 TronSigner 接口 */

// TronAddress 获取 Tron 地址
func (c *Client) TronAddress() address.Address {
	var resp GetAddressResponse
	if err := c.call("GetAddress", map[string]interface{}{
		"network": "tron",
	}, &resp); err != nil {
		c.logger.Error("failed to get tron address", map[string]any{"error": err.Error()})
		return address.Address{}
	}

	if resp.Error != "" {
		c.logger.Error("remote error getting tron address", map[string]any{"error": resp.Error})
		return address.Address{}
	}

	addr, err := address.Base58ToAddress(resp.Address)
	if err != nil {
		c.logger.Error("failed to parse tron address", map[string]any{"error": err.Error()})
		return address.Address{}
	}

	return addr
}

// TronPublicKey 获取 Tron 公钥
func (c *Client) TronPublicKey() []byte {
	var resp GetPublicKeyResponse
	if err := c.call("GetPublicKey", map[string]interface{}{
		"network": "tron",
	}, &resp); err != nil {
		c.logger.Error("failed to get tron public key", map[string]any{"error": err.Error()})
		return nil
	}

	if resp.Error != "" {
		c.logger.Error("remote error getting tron public key", map[string]any{"error": resp.Error})
		return nil
	}

	return resp.PublicKey
}

// SignTronTx 使用远程签名器对 Tron 交易进行签名
func (c *Client) SignTronTx(ctx context.Context, tx *core.Transaction) (*core.Transaction, error) {
	// 编码交易
	txData, err := proto.Marshal(tx)
	if err != nil {
		return nil, fmt.Errorf("failed to encode transaction: %w", err)
	}

	var resp SignTronTxResponse
	if err := c.call("SignTronTx", map[string]interface{}{
		"tx_data": txData,
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignTronTx IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	// 解码已签名的交易
	var signedTx core.Transaction
	if err := proto.Unmarshal(resp.SignedTxData, &signedTx); err != nil {
		return nil, fmt.Errorf("failed to decode signed transaction: %w", err)
	}

	return &signedTx, nil
}

// SignTronData 使用远程签名器对 Tron 数据进行签名
func (c *Client) SignTronData(ctx context.Context, data []byte) ([]byte, error) {
	var resp SignTronDataResponse
	if err := c.call("SignTronData", map[string]interface{}{
		"data": data,
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignTronData IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	return resp.Signature, nil
}

/* 实现 CosmosSigner 接口 */

// CosmosAddress 获取 Cosmos 地址
func (c *Client) CosmosAddress() cosmostypes.AccAddress {
	var resp GetAddressResponse
	if err := c.call("GetAddress", map[string]interface{}{
		"network": "cosmos",
	}, &resp); err != nil {
		c.logger.Error("failed to get cosmos address", map[string]any{"error": err.Error()})
		return nil
	}

	if resp.Error != "" {
		c.logger.Error("remote error getting cosmos address", map[string]any{"error": resp.Error})
		return nil
	}

	addr, err := cosmostypes.AccAddressFromBech32(resp.Address)
	if err != nil {
		c.logger.Error("failed to parse cosmos address", map[string]any{"error": err.Error()})
		return nil
	}

	return addr
}

// CosmosPubKey 获取 Cosmos 公钥
func (c *Client) CosmosPubKey() cryptotypes.PubKey {
	var resp GetPublicKeyResponse
	if err := c.call("GetPublicKey", map[string]interface{}{
		"network": "cosmos",
	}, &resp); err != nil {
		c.logger.Error("failed to get cosmos public key", map[string]any{"error": err.Error()})
		return nil
	}

	if resp.Error != "" {
		c.logger.Error("remote error getting cosmos public key", map[string]any{"error": resp.Error})
		return nil
	}

	// 返回 secp256k1 公钥
	return &secp256k1.PubKey{Key: resp.PublicKey}
}

// SignCosmosTx 使用远程签名器对 Cosmos 交易进行签名
func (c *Client) SignCosmosTx(ctx context.Context, signDoc *cosmostx.SignDoc) ([]byte, error) {
	// 将 SignDoc 编码为 gogo protobuf
	signDocBytes, err := gogoproto.Marshal(signDoc)
	if err != nil {
		return nil, fmt.Errorf("failed to encode sign doc: %w", err)
	}

	var resp SignCosmosTxResponse
	if err := c.call("SignCosmosTx", map[string]interface{}{
		"sign_doc": signDocBytes,
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignCosmosTx IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	return resp.Signature, nil
}

// SignCosmosData 使用远程签名器对 Cosmos 数据进行签名
func (c *Client) SignCosmosData(ctx context.Context, data []byte) ([]byte, error) {
	var resp SignCosmosDataResponse
	if err := c.call("SignCosmosData", map[string]interface{}{
		"data": data,
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignCosmosData IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	return resp.Signature, nil
}

/* 实现 CosethSigner 接口 */

// CosethAddress 获取 Coseth 地址
func (c *Client) CosethAddress() cosmostypes.AccAddress {
	var resp GetAddressResponse
	if err := c.call("GetAddress", map[string]interface{}{
		"network": "coseth",
	}, &resp); err != nil {
		c.logger.Error("failed to get coseth address", map[string]any{"error": err.Error()})
		return nil
	}

	if resp.Error != "" {
		c.logger.Error("remote error getting coseth address", map[string]any{"error": resp.Error})
		return nil
	}

	addr, err := cosmostypes.AccAddressFromBech32(resp.Address)
	if err != nil {
		c.logger.Error("failed to parse coseth address", map[string]any{"error": err.Error()})
		return nil
	}

	return addr
}

// CosethPubKey 获取 Coseth 公钥
func (c *Client) CosethPubKey() cryptotypes.PubKey {
	var resp GetPublicKeyResponse
	if err := c.call("GetPublicKey", map[string]interface{}{
		"network": "coseth",
	}, &resp); err != nil {
		c.logger.Error("failed to get coseth public key", map[string]any{"error": err.Error()})
		return nil
	}

	if resp.Error != "" {
		c.logger.Error("remote error getting coseth public key", map[string]any{"error": resp.Error})
		return nil
	}

	// 返回 ethsecp256k1 公钥
	return &ethsecp256k1.PubKey{Key: resp.PublicKey}
}

// SignCosethTx 使用远程签名器对 Coseth 交易进行签名
func (c *Client) SignCosethTx(ctx context.Context, signDoc *cosmostx.SignDoc) ([]byte, error) {
	// 将 SignDoc 编码为 gogo protobuf
	signDocBytes, err := gogoproto.Marshal(signDoc)
	if err != nil {
		return nil, fmt.Errorf("failed to encode sign doc: %w", err)
	}

	var resp SignCosethTxResponse
	if err := c.call("SignCosethTx", map[string]interface{}{
		"sign_doc": signDocBytes,
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignCosethTx IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	return resp.Signature, nil
}

// SignCosethData 使用远程签名器对 Coseth 数据进行签名
func (c *Client) SignCosethData(ctx context.Context, data []byte) ([]byte, error) {
	var resp SignCosethDataResponse
	if err := c.call("SignCosethData", map[string]interface{}{
		"data": data,
	}, &resp); err != nil {
		return nil, fmt.Errorf("failed to call SignCosethData IPC method: %w", err)
	}

	if resp.Error != "" {
		return nil, fmt.Errorf("remote error: %s", resp.Error)
	}

	return resp.Signature, nil
}
