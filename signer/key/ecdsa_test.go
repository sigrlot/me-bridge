package key

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"math/big"
	"testing"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// 测试用私钥（仅用于测试，请勿在生产环境使用）
	testPrivateKey = "dbcbc6b4ebfe5c6020628b4bc8f166fb5bd010e9b9998522216e27c4d42a52f8"
	// 对应的以太坊地址
	testEthAddress = "0x48E57fb8b0F909Ed8eFbb3c756117627dA602eC9"
	// 对应的Tron地址
	testTronAddress = "TGceajZv7QK4XLf7hsmud5iqzCv2aNdWVB"
	// 对应的 Cosmos 地址
	testCosmosAddress = "me16rqwncg802dyh5q927cqpu956xrn92289g0jg9"
	// 对应的 Coseth 地址
	testCosethAddress = "me1frjhlw9slyy7mrhmk0r4vytkyldxqtkf326amv"
)

func TestNewECDSASigner(t *testing.T) {
	tests := []struct {
		name    string
		keyStr  string
		wantErr bool
	}{
		{
			name:    "valid private key",
			keyStr:  testPrivateKey,
			wantErr: false,
		},
		{
			name:    "invalid private key - empty",
			keyStr:  "",
			wantErr: true,
		},
		{
			name:    "invalid private key - wrong format",
			keyStr:  "invalid_key",
			wantErr: true,
		},
		{
			name:    "invalid private key - wrong length",
			keyStr:  "1234567890abcdef",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signer, err := NewECDSASigner(tt.keyStr)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, signer)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, signer)
				assert.NotNil(t, signer.priKey)
				assert.NotNil(t, signer.pubKey)
			}
		})
	}
}

func TestECDSASigner_PubKey(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	pubKey := signer.PubKey()
	assert.NotNil(t, pubKey)
	assert.IsType(t, &ecdsa.PublicKey{}, pubKey)
}

func TestECDSASigner_SignData(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	testData := []byte("test message")

	sig, err := signer.SignData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig), "signature should be 64 bytes (r + s)")

	// 验证签名
	hash := sha256.Sum256(testData)
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:64])

	valid := ecdsa.Verify(signer.pubKey, hash[:], r, s)
	assert.True(t, valid, "signature should be valid")
}

func TestECDSASigner_Close(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	err = signer.Close()
	assert.NoError(t, err)
}

// ETHSigner 接口测试
func TestECDSASigner_EthAddress(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	addr := signer.EthAddress()
	assert.NotNil(t, addr)
	assert.Equal(t, testEthAddress, addr.Hex())
}

func TestECDSASigner_EthPublicKey(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	pubKey := signer.EthPublicKey()
	assert.NotNil(t, pubKey)
	assert.Greater(t, len(pubKey), 0)

	// 验证公钥可以转换回来
	parsedPubKey, err := ethcrypto.UnmarshalPubkey(pubKey)
	require.NoError(t, err)
	assert.Equal(t, signer.pubKey, parsedPubKey)
}

func TestECDSASigner_SignEthTx(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	chainID := big.NewInt(1) // Ethereum mainnet

	// 创建一个测试交易
	tx := types.NewTransaction(
		0, // nonce
		common.HexToAddress("0x1234567890abcdef"), // to
		big.NewInt(1000000000000000000),           // value (1 ETH)
		21000,                                     // gas limit
		big.NewInt(20000000000),                   // gas price (20 gwei)
		nil,                                       // data
	)

	signedTx, err := signer.SignEthTx(ctx, tx, chainID)
	require.NoError(t, err)
	assert.NotNil(t, signedTx)

	// 验证签名后的交易
	v, r, s := signedTx.RawSignatureValues()
	assert.NotNil(t, v)
	assert.NotNil(t, r)
	assert.NotNil(t, s)

	// 验证签名者地址
	ethSigner := types.LatestSignerForChainID(chainID)
	from, err := ethSigner.Sender(signedTx)
	require.NoError(t, err)
	assert.Equal(t, signer.EthAddress(), from)
}

func TestECDSASigner_SignEthData(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	testData := []byte("test ethereum data")

	sig, err := signer.SignEthData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 65, len(sig), "ethereum signature should be 65 bytes (r + s + v)")

	// 验证签名
	hash := ethcrypto.Keccak256(testData)
	pubKey, err := ethcrypto.SigToPub(hash, sig)
	require.NoError(t, err)

	recoveredAddr := ethcrypto.PubkeyToAddress(*pubKey)
	assert.Equal(t, signer.EthAddress(), recoveredAddr)
}

// TronSigner 接口测试
func TestECDSASigner_TronAddress(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	addr := signer.TronAddress()
	assert.NotEmpty(t, addr.String())
	// Tron 地址应该以 T 开头
	assert.Equal(t, "T", addr.String()[:1])
}

func TestECDSASigner_TronPublicKey(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	pubKey := signer.TronPublicKey()
	assert.NotNil(t, pubKey)
	assert.Greater(t, len(pubKey), 0)

	// Tron 使用相同的 ECDSA 公钥格式
	parsedPubKey, err := ethcrypto.UnmarshalPubkey(pubKey)
	require.NoError(t, err)
	assert.Equal(t, signer.pubKey, parsedPubKey)
}

func TestECDSASigner_SignTronData(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	testData := []byte("test tron data")

	sig, err := signer.SignTronData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 65, len(sig), "tron signature should be 65 bytes")

	// 验证签名
	hash := sha256.Sum256(testData)
	pubKey, err := ethcrypto.SigToPub(hash[:], sig)
	require.NoError(t, err)
	assert.NotNil(t, pubKey)
}

// CosmosSigner 接口测试
func TestECDSASigner_CosmosAddress(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	addr := signer.CosmosAddress()
	assert.NotNil(t, addr)
	assert.Greater(t, len(addr), 0)

	// 转换为 bech32 格式并验证
	bech32Addr, err := bech32.ConvertAndEncode("me", addr)
	require.NoError(t, err)
	assert.Equal(t, testCosmosAddress, bech32Addr)
}

func TestECDSASigner_CosmosPubKey(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	pubKey := signer.CosmosPubKey()
	assert.NotNil(t, pubKey)

	// 验证公钥字节
	pubKeyBytes := pubKey.Bytes()
	assert.NotNil(t, pubKeyBytes)
	assert.Greater(t, len(pubKeyBytes), 0)

	// 验证从公钥派生的地址与 CosmosAddress() 一致
	derivedAddr := cosmostypes.AccAddress(pubKey.Address().Bytes())
	cosmosAddr := signer.CosmosAddress()
	assert.Equal(t, cosmosAddr, derivedAddr)
}

func TestECDSASigner_SignCosmosTx(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	testTxData := []byte("test cosmos transaction data")

	sig, err := signer.SignCosmosTx(ctx, testTxData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig), "cosmos signature should be 64 bytes")
}

func TestECDSASigner_SignCosmosData(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	testData := []byte("test cosmos data")

	sig, err := signer.SignCosmosData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig), "cosmos signature should be 64 bytes")

	// 验证签名
	hash := sha256.Sum256(testData)
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:64])
	valid := ecdsa.Verify(signer.pubKey, hash[:], r, s)
	assert.True(t, valid, "signature should be valid")
}

// CosethSigner 接口测试
func TestECDSASigner_CosethAddress(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	addr := signer.CosethAddress()
	assert.NotNil(t, addr)
	assert.Greater(t, len(addr), 0)

	// 转换为 bech32 格式并验证
	bech32Addr, err := bech32.ConvertAndEncode("me", addr)
	require.NoError(t, err)
	assert.Equal(t, testCosethAddress, bech32Addr)
}

func TestECDSASigner_CosethPubKey(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	// 验证公钥字节
	pubKey := signer.CosethPubKey()
	assert.NotNil(t, pubKey)
	assert.Greater(t, len(pubKey), 0)

	// 对于 ethermint，地址派生方式不同
	// 它使用以太坊地址而不是从公钥直接派生
	ethAddr := signer.EthAddress()
	cosethAddr := signer.CosethAddress()
	assert.Equal(t, ethAddr.Bytes(), []byte(cosethAddr))
}

func TestECDSASigner_SignCosethTx(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	testTxData := []byte("test coseth transaction data")

	sig, err := signer.SignCosethTx(ctx, testTxData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig), "coseth signature should be 64 bytes")
}

func TestECDSASigner_SignCosethData(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	testData := []byte("test coseth data")

	sig, err := signer.SignCosethData(ctx, testData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig), "coseth signature should be 64 bytes")

	// 验证签名
	hash := sha256.Sum256(testData)
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:64])
	valid := ecdsa.Verify(signer.pubKey, hash[:], r, s)
	assert.True(t, valid, "signature should be valid")
}

// 接口实现测试
func TestECDSASigner_InterfaceCompliance(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	// 验证实现了所有接口
	var _ interface {
		SignData(context.Context, []byte) ([]byte, error)
		Close() error
	} = signer

	var _ interface {
		EthAddress() common.Address
		EthPublicKey() []byte
		SignEthTx(context.Context, *types.Transaction, *big.Int) (*types.Transaction, error)
		SignEthData(context.Context, []byte) ([]byte, error)
	} = signer
}

// 并发安全性测试
func TestECDSASigner_ConcurrentSignData(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()
	numGoroutines := 10
	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			defer func() { done <- true }()

			testData := []byte("concurrent test message")
			sig, err := signer.SignData(ctx, testData)
			assert.NoError(t, err)
			assert.NotNil(t, sig)
			assert.Equal(t, 64, len(sig))
		}(i)
	}

	// 等待所有 goroutine 完成
	for i := 0; i < numGoroutines; i++ {
		<-done
	}
}

// 边界测试
func TestECDSASigner_SignEmptyData(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()

	// 测试空数据签名
	sig, err := signer.SignData(ctx, []byte{})
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig))
}

func TestECDSASigner_SignLargeData(t *testing.T) {
	signer, err := NewECDSASigner(testPrivateKey)
	require.NoError(t, err)

	ctx := context.Background()

	// 测试大数据签名
	largeData := make([]byte, 1024*1024) // 1MB
	for i := range largeData {
		largeData[i] = byte(i % 256)
	}

	sig, err := signer.SignData(ctx, largeData)
	require.NoError(t, err)
	assert.NotNil(t, sig)
	assert.Equal(t, 64, len(sig))
}
