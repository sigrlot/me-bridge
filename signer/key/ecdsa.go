package key

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/evmos/ethermint/crypto/ethsecp256k1"
	tronaddr "github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/client/transaction"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer"
)

var (
	_ signer.Signer       = (*ECDSASigner)(nil)
	_ signer.ETHSigner    = (*ECDSASigner)(nil)
	_ signer.TronSigner   = (*ECDSASigner)(nil)
	_ signer.CosmosSigner = (*ECDSASigner)(nil)
	_ signer.CosethSigner = (*ECDSASigner)(nil)
)

// ECDSASigner 使用本地 ECDSA 私钥实现 signer.Signer 接口
type ECDSASigner struct {
	priKey *ecdsa.PrivateKey
	pubKey *ecdsa.PublicKey

	logger log.Logger
}

// NewECDSASigner 从十六进制编码的私钥字符串创建一个 KeySigner 实例
func NewECDSASigner(keyStr string) (*ECDSASigner, error) {
	privKey, err := crypto.HexToECDSA(keyStr)
	if err != nil {
		return nil, fmt.Errorf("keysigner: invalid private key: %w", err)
	}

	return &ECDSASigner{
		priKey: privKey,
		pubKey: privKey.Public().(*ecdsa.PublicKey),
		logger: *log.WithComponent("ECDSASigner"),
	}, nil
}

// PubKey 返回 ECDSA 公钥
func (s *ECDSASigner) PubKey() *ecdsa.PublicKey {
	return s.pubKey
}

// SignData 实现 Signer 接口，使用 ECDSA 私钥对任意数据进行签名
func (s *ECDSASigner) SignData(ctx context.Context, data []byte) ([]byte, error) {
	hash := sha256.Sum256(data)

	sig_r, sig_s, err := ecdsa.Sign(rand.Reader, s.priKey, hash[:])
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign data: %w", err)
	}

	// 将 r 和 s 序列化为字节（各 32 字节）
	signature := make([]byte, 64)
	sig_r.FillBytes(signature[:32])
	sig_s.FillBytes(signature[32:64])

	return signature, nil
}

func (s *ECDSASigner) Close() error {
	return nil
}

/* 实现 ETHSigner 接口 */

func (s *ECDSASigner) EthAddress() common.Address {
	return crypto.PubkeyToAddress(*s.pubKey)
}

func (s *ECDSASigner) EthPublicKey() []byte {
	return crypto.FromECDSAPub(s.pubKey)
}

func (s *ECDSASigner) SignEthTx(ctx context.Context, tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	ethSigner := types.LatestSignerForChainID(chainID)
	signedTx, err := types.SignTx(tx, ethSigner, s.priKey)
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign transaction: %w", err)
	}
	return signedTx, nil
}

func (s *ECDSASigner) SignEthData(ctx context.Context, data []byte) ([]byte, error) {
	hash := crypto.Keccak256(data)
	sig, err := crypto.Sign(hash, s.priKey)
	if err != nil {
		return nil, err
	}
	return sig, nil
}

/* 实现 TronSigner 接口 */

func (s *ECDSASigner) TronAddress() tronaddr.Address {
	return tronaddr.PubkeyToAddress(*s.pubKey)
}

func (s *ECDSASigner) TronPublicKey() []byte {
	return crypto.FromECDSAPub(s.pubKey)
}

func (s *ECDSASigner) SignTronTx(ctx context.Context, tx *core.Transaction) (*core.Transaction, error) {
	return transaction.SignTransactionECDSA(tx, s.priKey)
}

func (s *ECDSASigner) SignTronData(ctx context.Context, data []byte) ([]byte, error) {
	hash := sha256.Sum256(data)
	signature, err := crypto.Sign(hash[:], s.priKey)
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign tron data: %w", err)
	}
	return signature, nil
}

/* 实现 CosmosSigner 接口 */

func (s *ECDSASigner) CosmosAddress() cosmostypes.AccAddress {
	// 使用cosmos公钥获取地址
	pubKey := s.CosmosPubKey()
	return pubKey.Address().Bytes()
}

func (s *ECDSASigner) CosmosPubKey() cryptotypes.PubKey {
	// 将 ecdsa.PublicKey 转换为 secp256k1 格式
	pubBytes := crypto.CompressPubkey(s.pubKey)
	return &secp256k1.PubKey{Key: pubBytes}
}

func (s *ECDSASigner) SignCosmosTx(ctx context.Context, data []byte) ([]byte, error) {
	return s.SignCosmosData(ctx, data)
}

func (s *ECDSASigner) SignCosmosData(ctx context.Context, data []byte) ([]byte, error) {
	// Cosmos 使用 SHA256 哈希
	hash := sha256.Sum256(data)

	// 使用 ECDSA 签名
	sig_r, sig_s, err := ecdsa.Sign(rand.Reader, s.priKey, hash[:])
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign cosmos data: %w", err)
	}

	// 将签名序列化为 DER 格式（Cosmos 期望的格式）
	signature := make([]byte, 64)
	sig_r.FillBytes(signature[:32])
	sig_s.FillBytes(signature[32:64])

	return signature, nil
}

/* 实现 CosethSigner 接口 */

// CosethAddress 返回 Coseth 地址
func (s *ECDSASigner) CosethAddress() cosmostypes.AccAddress {
	// 包装以太坊地址
	return cosmostypes.AccAddress(s.EthAddress().Bytes())
}

// CosethPubKey 返回 Coseth 公钥
func (s *ECDSASigner) CosethPubKey() cryptotypes.PubKey {
	// 包装以太坊公钥
	return &ethsecp256k1.PubKey{
		Key: s.EthPublicKey(),
	}
}

func (s *ECDSASigner) SignCosethTx(ctx context.Context, data []byte) ([]byte, error) {
	return s.SignCosethData(ctx, data)
}

func (s *ECDSASigner) SignCosethData(ctx context.Context, data []byte) ([]byte, error) {
	// 使用以太坊的方式进行签名
	return s.SignEthData(ctx, data)
}
