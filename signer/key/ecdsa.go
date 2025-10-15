package key

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	tronaddr "github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer"
)

var _ signer.ETHSigner = (*ECDSASigner)(nil)

// _ signer.TronSigner   = (*ECDSASigner)(nil)
// _ signer.CosmosSigner = (*ECDSASigner)(nil)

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

func (ks *ECDSASigner) EthPublicKey() string {
	pubBytes := ethcrypto.FromECDSAPub(ks.pubKey)
	return fmt.Sprintf("0x%x", pubBytes)
}

func (ks *ECDSASigner) EthAddress() string {
	return ethcrypto.PubkeyToAddress(*ks.pubKey).String()
}

func (ks *ECDSASigner) TronAddress() string {
	return tronaddr.PubkeyToAddress(*ks.pubKey).String()
}

// SignEthTx 实现 ETHSigner 接口
func (ks *ECDSASigner) SignEthTx(ctx context.Context, tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	ethSigner := types.LatestSignerForChainID(chainID)
	signedTx, err := types.SignTx(tx, ethSigner, ks.priKey)
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign transaction: %w", err)
	}
	return signedTx, nil
}

// SignTronTx 实现 TronSigner 接口
func (ks *ECDSASigner) SignTronTx(ctx context.Context, rawTx []byte) ([]byte, error) {
	return ks.SignData(ctx, rawTx, false)
}

// SignCosmosTx 实现 CosmosSigner 接口
func (ks *ECDSASigner) SignCosmosTx(ctx context.Context, rawTx []byte) ([]byte, error) {
	preHashed := len(rawTx) == crypto.DigestLength
	return ks.SignData(ctx, rawTx, preHashed)
}

// SignData 使用私钥对数据签名，返回 65 字节签名（R||S||V）
func (ks *ECDSASigner) SignData(ctx context.Context, data []byte, preHashed bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("keysigner: data is empty")
	}

	var digest []byte
	if preHashed {
		digest = data
	} else {
		sum := sha256.Sum256(data)
		digest = sum[:]
	}

	signature, err := crypto.Sign(digest, ks.priKey)
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign data: %w", err)
	}

	return signature, nil
}

func (ks *ECDSASigner) Close() error {
	return nil
}
