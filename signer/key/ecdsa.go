package key

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"

	// "cosmossdk.io/api/cosmos/crypto/secp256k1"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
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
)

// ECDSASigner 使用本地 ECDSA 私钥实现 signer.Signer 接口
type ECDSASigner struct {
	priKey *ecdsa.PrivateKey
	pubKey *ecdsa.PublicKey

	logger log.Logger
}

// NewECDSASigner 从十六进制编码的私钥字符串创建一个 KeySigner 实例
func NewECDSASigner(keyStr string) (*ECDSASigner, error) {
	privKey, err := ethcrypto.HexToECDSA(keyStr)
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
	return ethcrypto.PubkeyToAddress(*s.pubKey)
}

func (s *ECDSASigner) EthPublicKey() []byte {
	return ethcrypto.FromECDSAPub(s.pubKey)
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
	return ethcrypto.FromECDSAPub(s.pubKey)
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
	pubBytes := ethcrypto.FromECDSAPub(s.pubKey)
	sha := sha256.Sum256(pubBytes)
	return cosmostypes.AccAddress(sha[:])
}

func (s *ECDSASigner) CosmosPubKey() cryptotypes.PubKey {
	pubBytes := ethcrypto.FromECDSAPub(s.pubKey)
	return &secp256k1.PubKey{Key: pubBytes}
}

func (s *ECDSASigner) SignCosmosTx(ctx context.Context, data []byte) ([]byte, error) {
	return s.SignCosmosData(ctx, data)
}

func (s *ECDSASigner) SignCosmosData(ctx context.Context, data []byte) ([]byte, error) {
	sum := sha256.Sum256(data)
	digest := sum[:]

	signature, err := crypto.Sign(digest, s.priKey)
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign cosmos data: %w", err)
	}

	return signature, nil
}
