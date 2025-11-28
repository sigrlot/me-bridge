package grpc

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"fmt"
	"math/big"
	"os"
	"testing"
	"time"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	cosmostx "github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/gogoproto/proto"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	tronaddr "github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/keystore"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	"github.com/st-chain/me-bridge/signer/key"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// 测试用私钥（仅用于测试，请勿在生产环境使用）
	testPrivateKey = "dbcbc6b4ebfe5c6020628b4bc8f166fb5bd010e9b9998522216e27c4d42a52f8"
	// 消息签名私钥
	testMsgPrivateKey = "33830e7d4826bfbdc610b426d10b0c50787e0cffb22947dc1d4f1239b9794ca9"
	// 对应的以太坊地址
	testEthAddress = "0x48E57fb8b0F909Ed8eFbb3c756117627dA602eC9"
	// 对应的Tron地址
	testTronAddress = "TGceajZv7QK4XLf7hsmud5iqzCv2aNdWVB"
	// 对应的 Cosmos 地址
	testCosmosAddress = "me16rqwncg802dyh5q927cqpu956xrn92289g0jg9"
	// 对应的 Coseth 地址
	testCosethAddress = "me1frjhlw9slyy7mrhmk0r4vytkyldxqtkf326amv"
)

var (
	rawSigner   *key.ECDSASigner
	msgSigner   *key.ECDSASigner
	msgVerifier *key.ECDSAVerifier
	server      *Server
	serverType  = "tcp"
	serverURI   = "localhost:8081"
)

func TestMain(m *testing.M) {
	var err error

	// 创建测试 ECDSA 签名器
	rawSigner, err = key.NewECDSASigner(testPrivateKey)
	if err != nil {
		panic(fmt.Errorf("Failed to create ECDSA signer: %w", err))
	}

	msgSigner, err = key.NewECDSASigner(testMsgPrivateKey)
	if err != nil {
		panic(fmt.Errorf("Failed to create message ECDSA signer: %w", err))
	}

	msgVerifier = key.NewECDSAVerifier(msgSigner.PubKey())

	// 创建简单的交易限制（允许所有交易）
	txRestriction := TxRestriction{
		ETHTxRestrictionFunc:    func(*types.Transaction) bool { return true },
		TronTxRestrictionFunc:   func(*core.Transaction) bool { return true },
		CosmosTxRestrictionFunc: func(*cosmostx.SignDoc) bool { return true },
		CosethTxRestrictionFunc: func(*cosmostx.SignDoc) bool { return true },
	}

	// 创建 GRPC 服务器
	server, err = NewServer(serverType, serverURI, rawSigner, msgVerifier, txRestriction)
	if err != nil {
		panic(fmt.Errorf("Failed to create GRPC server: %w", err))
	}

	// 启动 GRPC 服务器（在协程中）
	go func() {
		if err := server.Start(); err != nil {
			panic(fmt.Errorf("Failed to start GRPC server: %w", err))
		}
	}()
	time.Sleep(2 * time.Second) // 等待服务器启动

	// 运行测试
	code := m.Run()

	// 清理资源
	server.Stop()
	rawSigner.Close()

	os.Exit(code)
}

func TestGRPCSigner_Close(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)

	err = signer.Close()
	assert.NoError(t, err)
}

// ETHSigner 接口测试
func TestGRPCSigner_EthAddress(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	addr := signer.EthAddress()
	assert.NotNil(t, addr)
	assert.Equal(t, testEthAddress, addr.Hex())
}

func TestGRPCSigner_EthPublicKey(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	pubKey := signer.EthPublicKey()
	assert.NotNil(t, pubKey)
	assert.Greater(t, len(pubKey), 0)

	// 验证公钥转换
	parsedPubKey, err := ethcrypto.UnmarshalPubkey(pubKey)
	require.NoError(t, err)
	assert.Equal(t, rawSigner.PubKey(), parsedPubKey)

	// 验证地址派生
	recoveredAddr := ethcrypto.PubkeyToAddress(*parsedPubKey)
	assert.Equal(t, signer.EthAddress(), recoveredAddr)
}

func TestGRPCSigner_SignEthTx(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	ctx := context.Background()
	chainID := big.NewInt(1) // Ethereum mainnet

	// 创建交易
	tx := types.NewTransaction(
		0, // nonce
		common.HexToAddress("0x1234567890abcdef"),
		big.NewInt(1000000000000000000),
		21000,
		big.NewInt(20000000000),
		nil,
	)

	signedTx, err := signer.SignEthTx(ctx, tx, chainID)
	require.NoError(t, err)
	assert.NotNil(t, signedTx)

	// 签名交易
	v, r, s := signedTx.RawSignatureValues()
	assert.NotNil(t, v)
	assert.NotNil(t, r)
	assert.NotNil(t, s)

	// 验证签名
	ethSigner := types.LatestSignerForChainID(chainID)
	from, err := ethSigner.Sender(signedTx)
	require.NoError(t, err)
	assert.Equal(t, signer.EthAddress(), from)
}

func TestGRPCSigner_SignEthData(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	ctx := context.Background()
	testData := []byte("test ethereum data")

	// 签名数据
	sig, err := signer.SignEthData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 65, len(sig), "ethereum signature should be 65 bytes (r + s + v)")

	// 验证签名
	recoveredPubKey, err := ethcrypto.Ecrecover(accounts.TextHash(testData), sig)
	assert.NoError(t, err)
	assert.Equal(t, signer.EthPublicKey(), recoveredPubKey)
}

// TronSigner 接口测试
func TestGRPCSigner_TronAddress(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	addr := signer.TronAddress()
	assert.NotEmpty(t, addr.String())
	assert.Equal(t, testTronAddress, addr.String())
}

func TestGRPCSigner_TronPublicKey(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	pubKey := signer.TronPublicKey()
	assert.NotNil(t, pubKey)
	assert.Greater(t, len(pubKey), 0)

	// 验证公钥转换
	parsedPubKey, err := ethcrypto.UnmarshalPubkey(pubKey)
	require.NoError(t, err)
	assert.Equal(t, rawSigner.PubKey(), parsedPubKey)

	// 验证地址派生
	recoveredAddr := tronaddr.PubkeyToAddress(*parsedPubKey)
	assert.Equal(t, signer.TronAddress().String(), recoveredAddr.String())
}

func TestGRPCSigner_SignTronTx(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	ctx := context.Background()

	// 创建交易
	tx := &core.Transaction{
		RawData: &core.TransactionRaw{
			Timestamp:     1234567890000,
			Expiration:    1234667890000,
			RefBlockBytes: []byte{0x00, 0x00},
			RefBlockHash:  []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
		},
	}

	// 签名交易
	signedTx, err := signer.SignTronTx(ctx, tx)
	require.NoError(t, err)
	assert.NotNil(t, signedTx)
	assert.NotNil(t, signedTx.Signature)
	assert.Equal(t, 65, len(signedTx.Signature[0]), "tron signature should be 65 bytes")

	// 验证签名
	rawDataBytes, err := proto.Marshal(signedTx.RawData)
	require.NoError(t, err)
	txHash := sha256.Sum256(rawDataBytes)
	recoveredPubKey, err := ethcrypto.SigToPub(txHash[:], signedTx.Signature[0])
	require.NoError(t, err)
	assert.Equal(t, rawSigner.PubKey(), recoveredPubKey)
}

func TestGRPCSigner_SignTronData(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	ctx := context.Background()
	testData := []byte("test tron data")

	// 签名数据
	sig, err := signer.SignTronData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 65, len(sig), "tron signature should be 65 bytes")

	// 验证签名
	hash := keystore.TextHash(testData, true)
	recoveredPubKey, err := ethcrypto.Ecrecover(hash, sig)
	require.NoError(t, err)
	ecdsaPubKey, err := ethcrypto.UnmarshalPubkey(recoveredPubKey)
	require.NoError(t, err)
	assert.Equal(t, rawSigner.PubKey(), ecdsaPubKey)
}

// CosmosSigner 接口测试
func TestGRPCSigner_CosmosAddress(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	addr := signer.CosmosAddress()
	assert.NotNil(t, addr)
	assert.Greater(t, len(addr), 0)
	assert.Equal(t, testCosmosAddress, addr.String())
}

func TestGRPCSigner_CosmosPubKey(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	pubKey := signer.CosmosPubKey()
	assert.NotNil(t, pubKey)
	assert.Greater(t, len(pubKey.Bytes()), 0)

	// 验证公钥转换
	ecdsaPubKey, err := ethcrypto.DecompressPubkey(pubKey.Bytes())
	require.NoError(t, err)
	assert.Equal(t, rawSigner.PubKey(), ecdsaPubKey)

	// 验证地址派生
	derivedAddr := cosmostypes.AccAddress(pubKey.Address().Bytes())
	cosmosAddr := signer.CosmosAddress()
	assert.Equal(t, cosmosAddr, derivedAddr)
}

func TestGRPCSigner_SignCosmosTx(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	ctx := context.Background()

	// 创建交易
	signDoc := &cosmostx.SignDoc{
		BodyBytes:     []byte("test coseth transaction data"),
		AuthInfoBytes: []byte("test auth info"),
		ChainId:       "test-chain",
		AccountNumber: 1,
	}
	docByte, err := proto.Marshal(signDoc)
	require.NoError(t, err)

	// 签名交易
	sig, err := signer.SignCosmosTx(ctx, signDoc)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig), "cosmos signature should be 64 bytes")

	// 验证签名
	hash := sha256.Sum256(docByte)
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:64])
	valid := ecdsa.Verify(rawSigner.PubKey(), hash[:], r, s)
	assert.True(t, valid, "signature should be valid")
}

func TestGRPCSigner_SignCosmosData(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	ctx := context.Background()
	testData := []byte("test cosmos data")

	// 签名数据
	sig, err := signer.SignCosmosData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig), "cosmos signature should be 64 bytes")

	// 验证签名
	hash := sha256.Sum256(testData)
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:64])
	valid := ecdsa.Verify(rawSigner.PubKey(), hash[:], r, s)
	assert.True(t, valid, "signature should be valid")
}

// CosethSigner 接口测试
func TestGRPCSigner_CosethAddress(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	addr := signer.CosethAddress()
	assert.NotNil(t, addr)
	assert.Greater(t, len(addr), 0)
	assert.Equal(t, testCosethAddress, addr.String())
}

func TestGRPCSigner_CosethPubKey(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	pubKey := signer.CosethPubKey()
	assert.NotNil(t, pubKey)
	assert.Greater(t, len(pubKey.Bytes()), 0)

	// 验证公钥转换
	ecdsaPubKey, err := ethcrypto.DecompressPubkey(pubKey.Bytes())
	require.NoError(t, err)
	assert.Equal(t, rawSigner.PubKey(), ecdsaPubKey)

	// 验证地址派生
	cosethAddr := signer.CosethAddress()
	derivedAddr := cosmostypes.AccAddress(pubKey.Address().Bytes())
	assert.Equal(t, cosethAddr, derivedAddr)
}

func TestGRPCSigner_SignCosethTx(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	ctx := context.Background()

	// 创建交易
	signDoc := &cosmostx.SignDoc{
		BodyBytes:     []byte("test coseth transaction data"),
		AuthInfoBytes: []byte("test auth info"),
		ChainId:       "test-chain",
		AccountNumber: 1,
	}
	docBytes, err := proto.Marshal(signDoc)
	require.NoError(t, err)

	// 签名交易
	sig, err := signer.SignCosethTx(ctx, signDoc)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 65, len(sig), "coseth signature should be 65 bytes")

	// 验证签名
	hash := ethcrypto.Keccak256(docBytes)
	recoveredPubKey, err := ethcrypto.Ecrecover(hash, sig)
	require.NoError(t, err)
	ecdsaPubKey, err := ethcrypto.UnmarshalPubkey(recoveredPubKey)
	require.NoError(t, err)
	assert.Equal(t, rawSigner.PubKey(), ecdsaPubKey)
}

func TestGRPCSigner_SignCosethData(t *testing.T) {
	signer, err := NewClient(serverURI, msgSigner)
	require.NoError(t, err)
	defer signer.Close()

	ctx := context.Background()
	testData := []byte("test coseth data")

	// 签名数据
	sig, err := signer.SignCosethData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 65, len(sig), "coseth signature should be 65 bytes")

	// 验证签名
	hash := ethcrypto.Keccak256(testData)
	recoveredPubKey, err := ethcrypto.Ecrecover(hash, sig)
	require.NoError(t, err)
	ecdsaPubKey, err := ethcrypto.UnmarshalPubkey(recoveredPubKey)
	require.NoError(t, err)
	assert.Equal(t, rawSigner.PubKey(), ecdsaPubKey)
}
