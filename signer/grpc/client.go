package grpc

import (
	"context"
	"math/big"
	"time"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	cosmostx "github.com/cosmos/cosmos-sdk/types/tx"
	ethcommon "github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/evmos/ethermint/crypto/ethsecp256k1"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	gogoproto "github.com/gogo/protobuf/proto"
	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/log"
	sign "github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/signer/grpc/api"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

var (
	_ sign.Signer       = (*Client)(nil)
	_ sign.ETHSigner    = (*Client)(nil)
	_ sign.TronSigner   = (*Client)(nil)
	_ sign.CosmosSigner = (*Client)(nil)
	_ sign.CosethSigner = (*Client)(nil)
)

// Client gRPC 签名客户端
type Client struct {
	conn      *grpc.ClientConn
	msgSigner sign.Signer // 用于消息验证的签名器
	logger    log.Logger
	cache     map[string][]byte // 缓存地址和公钥

	ethClient    api.ETHSignerClient
	tronClient   api.TronSignerClient
	cosmosClient api.CosmosSignerClient
	cosethClient api.CosethSignerClient
}

// NewClient 创建新的 gRPC 客户端
func NewClient(addr string, msgSigner sign.Signer) (*Client, error) {
	conn, err := common.NewGrpcClient(addr, 30*time.Second)
	if err != nil {
		return nil, err
	}

	return &Client{
		conn:      conn,
		msgSigner: msgSigner,
		logger:    *log.WithComponent("signer-client"),
		cache:     make(map[string][]byte),

		ethClient:    api.NewETHSignerClient(conn),
		tronClient:   api.NewTronSignerClient(conn),
		cosmosClient: api.NewCosmosSignerClient(conn),
		cosethClient: api.NewCosethSignerClient(conn),
	}, nil
}

// Close 关闭客户端连接
func (c *Client) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

/* 实现 Signer 接口 */

// SignData 使用签名器对数据进行签名
// 注意：仅用于消息验证
func (c *Client) SignData(ctx context.Context, data []byte) ([]byte, error) {
	return c.msgSigner.SignData(ctx, data)
}

/* 实现 ETHSigner 接口 */

// EthAddress 获取以太坊地址
func (c *Client) EthAddress() ethcommon.Address {
	if val, ok := c.cache["eth_address"]; ok {
		return ethcommon.BytesToAddress(val)
	}

	ctx := context.Background()
	resp, err := c.ethClient.EthAddress(ctx, &api.EthAddressRequest{})
	if err != nil {
		c.logger.Error("failed to get ETH address", map[string]any{"error": err})
		return ethcommon.Address{}
	}
	c.cache["eth_address"] = resp.Address
	return ethcommon.BytesToAddress(resp.Address)
}

// EthPublicKey 获取以太坊公钥
func (c *Client) EthPublicKey() []byte {
	if val, ok := c.cache["eth_public_key"]; ok {
		return val
	}

	ctx := context.Background()
	resp, err := c.ethClient.EthPublicKey(ctx, &api.EthPublicKeyRequest{})
	if err != nil {
		c.logger.Error("failed to get ETH public key", map[string]any{"error": err})
		return nil
	}
	c.cache["eth_public_key"] = resp.PublicKey
	return resp.PublicKey
}

// SignEthTx 使用远程签名器对以太坊交易进行签名
func (c *Client) SignEthTx(ctx context.Context, tx *ethtypes.Transaction, chainID *big.Int) (*ethtypes.Transaction, error) {
	// 编码交易
	txData, err := rlp.EncodeToBytes(tx)
	if err != nil {
		return nil, err
	}

	chainIDStr := chainID.String()

	// 对请求数据进行签名
	requestData := append(txData, []byte(chainIDStr)...)
	signature, err := c.msgSigner.SignData(ctx, requestData)
	if err != nil {
		return nil, err
	}

	req := &api.SignEthTxRequest{
		RawTx:     txData,
		ChainId:   chainIDStr,
		Signature: signature,
	}

	resp, err := c.ethClient.SignEthTx(ctx, req)
	if err != nil {
		return nil, err
	}

	// 解码已签名的交易
	var signedTx ethtypes.Transaction
	if err := rlp.DecodeBytes(resp.SignedTx, &signedTx); err != nil {
		return nil, err
	}

	return &signedTx, nil
}

// SignEthData 使用远程签名器对以太坊数据进行签名
func (c *Client) SignEthData(ctx context.Context, data []byte) ([]byte, error) {
	// 对请求数据进行签名
	signature, err := c.msgSigner.SignData(ctx, data)
	if err != nil {
		return nil, err
	}

	req := &api.SignEthDataRequest{
		Data:      data,
		Signature: signature,
	}
	resp, err := c.ethClient.SignEthData(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Signature, nil
}

/* 实现 TronSigner 接口 */

// TronAddress 获取 Tron 地址
func (c *Client) TronAddress() address.Address {
	if val, ok := c.cache["tron_address"]; ok {
		return address.Address(val)
	}

	ctx := context.Background()
	resp, err := c.tronClient.TronAddress(ctx, &api.TronAddressRequest{})
	if err != nil {
		c.logger.Error("failed to get Tron address", map[string]any{"error": err})
		return address.Address{}
	}
	c.cache["tron_address"] = resp.Address
	return address.Address(resp.Address)
}

// TronPublicKey 获取 Tron 公钥
func (c *Client) TronPublicKey() []byte {
	if val, ok := c.cache["tron_public_key"]; ok {
		return val
	}

	ctx := context.Background()
	resp, err := c.tronClient.TronPublicKey(ctx, &api.TronPublicKeyRequest{})
	if err != nil {
		c.logger.Error("failed to get Tron public key", map[string]any{"error": err})
		return nil
	}
	c.cache["tron_public_key"] = resp.PublicKey
	return resp.PublicKey
}

// SignTronTx 使用远程签名器对 Tron 交易进行签名
func (c *Client) SignTronTx(ctx context.Context, tx *core.Transaction) (*core.Transaction, error) {
	// 编码交易
	txData, err := proto.Marshal(tx)
	if err != nil {
		return nil, err
	}

	// 对请求数据进行签名
	signature, err := c.msgSigner.SignData(ctx, txData)
	if err != nil {
		return nil, err
	}

	req := &api.SignTronTxRequest{
		RawTx:     txData,
		Signature: signature,
	}
	resp, err := c.tronClient.SignTronTx(ctx, req)
	if err != nil {
		return nil, err
	}

	// 解码已签名的交易
	var signedTx core.Transaction
	if err := proto.Unmarshal(resp.SignedTx, &signedTx); err != nil {
		return nil, err
	}

	return &signedTx, nil
}

// SignTronData 使用远程签名器对 Tron 数据进行签名
func (c *Client) SignTronData(ctx context.Context, data []byte) ([]byte, error) {
	// 对请求数据进行签名
	signature, err := c.msgSigner.SignData(ctx, data)
	if err != nil {
		return nil, err
	}

	req := &api.SignTronDataRequest{
		Data:      data,
		Signature: signature,
	}
	resp, err := c.tronClient.SignTronData(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Signature, nil
}

/* 实现 CosmosSigner 接口 */

// CosmosAddress 获取 Cosmos 地址
func (c *Client) CosmosAddress() cosmostypes.AccAddress {
	if val, ok := c.cache["cosmos_address"]; ok {
		return val
	}

	ctx := context.Background()
	resp, err := c.cosmosClient.CosmosAddress(ctx, &api.CosmosAddressRequest{})
	if err != nil {
		c.logger.Error("failed to get Cosmos address", map[string]any{"error": err})
		return nil
	}
	c.cache["cosmos_address"] = resp.Address
	return resp.Address
}

// CosmosPubKey 获取 Cosmos 公钥
func (c *Client) CosmosPubKey() cryptotypes.PubKey {
	if val, ok := c.cache["cosmos_public_key"]; ok {
		return &secp256k1.PubKey{Key: val}
	}

	ctx := context.Background()
	resp, err := c.cosmosClient.CosmosPublicKey(ctx, &api.CosmosPublicKeyRequest{})
	if err != nil {
		c.logger.Error("failed to get Cosmos public key", map[string]any{"error": err})
		return &secp256k1.PubKey{}
	}
	c.cache["cosmos_public_key"] = resp.PublicKey
	return &secp256k1.PubKey{Key: resp.PublicKey}
}

// SignCosmosTx 使用远程签名器对 Cosmos 交易进行签名
func (c *Client) SignCosmosTx(ctx context.Context, signDoc *cosmostx.SignDoc) ([]byte, error) {
	// 编码 SignDoc 为 protobuf (使用gogo/protobuf)
	docBytes, err := gogoproto.Marshal(signDoc)
	if err != nil {
		return nil, err
	}

	// 对请求数据进行签名
	signature, err := c.msgSigner.SignData(ctx, docBytes)
	if err != nil {
		return nil, err
	}

	req := &api.SignCosmosTxRequest{
		SignDoc:   docBytes,
		Signature: signature,
	}
	resp, err := c.cosmosClient.SignCosmosTx(ctx, req)
	if err != nil {
		return nil, err
	}

	return resp.Signature, nil
}

// SignCosmosData 使用远程签名器对 Cosmos 数据进行签名
func (c *Client) SignCosmosData(ctx context.Context, data []byte) ([]byte, error) {
	// 对请求数据进行签名
	signature, err := c.msgSigner.SignData(ctx, data)
	if err != nil {
		return nil, err
	}

	req := &api.SignCosmosDataRequest{
		Data:      data,
		Signature: signature,
	}
	resp, err := c.cosmosClient.SignCosmosData(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Signature, nil
}

/* 实现 CosethSigner 接口 */

// CosethAddress 获取 Coseth 地址
func (c *Client) CosethAddress() cosmostypes.AccAddress {
	if val, ok := c.cache["coseth_address"]; ok {
		return val
	}

	ctx := context.Background()
	resp, err := c.cosethClient.CosethAddress(ctx, &api.CosethAddressRequest{})
	if err != nil {
		c.logger.Error("failed to get Coseth address", map[string]any{"error": err})
		return nil
	}
	c.cache["coseth_address"] = resp.Address
	return resp.Address
}

// CosethPubKey 获取 Coseth 公钥
func (c *Client) CosethPubKey() cryptotypes.PubKey {
	if val, ok := c.cache["coseth_public_key"]; ok {
		return &ethsecp256k1.PubKey{Key: val}
	}

	ctx := context.Background()
	resp, err := c.cosethClient.CosethPublicKey(ctx, &api.CosethPublicKeyRequest{})
	if err != nil {
		c.logger.Error("failed to get Coseth public key", map[string]any{"error": err})
		return &ethsecp256k1.PubKey{}
	}
	c.cache["coseth_public_key"] = resp.PublicKey
	return &ethsecp256k1.PubKey{Key: resp.PublicKey}
}

// SignCosethTx 使用远程签名器对 Coseth 交易进行签名
func (c *Client) SignCosethTx(ctx context.Context, signDoc *cosmostx.SignDoc) ([]byte, error) {
	// 编码 SignDoc 为 protobuf (使用gogo/protobuf)
	docBytes, err := gogoproto.Marshal(signDoc)
	if err != nil {
		return nil, err
	}

	// 对请求数据进行签名
	signature, err := c.msgSigner.SignData(ctx, docBytes)
	if err != nil {
		return nil, err
	}

	req := &api.SignCosethTxRequest{
		SignDoc:   docBytes,
		Signature: signature,
	}
	resp, err := c.cosethClient.SignCosethTx(ctx, req)
	if err != nil {
		return nil, err
	}

	return resp.Signature, nil
}

// SignCosethData 使用远程签名器对 Coseth 数据进行签名
func (c *Client) SignCosethData(ctx context.Context, data []byte) ([]byte, error) {
	// 对请求数据进行签名
	signature, err := c.msgSigner.SignData(ctx, data)
	if err != nil {
		return nil, err
	}

	req := &api.SignCosethDataRequest{
		Data:      data,
		Signature: signature,
	}
	resp, err := c.cosethClient.SignCosethData(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Signature, nil
}
