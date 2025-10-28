package key

import (
	"context"
	"crypto/ecdsa"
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

func (s *ECDSASigner) PubKey() *ecdsa.PublicKey {
	return s.pubKey
}

func (s *ECDSASigner) Address(network string) (string, error) {
	switch network {
	case "eth":
		return s.EthAddress().String(), nil
	case "tron":
		return s.TronAddress().String(), nil
	case "cosmos", "meta":
		return s.CosmosAddress().String(), nil
	default:
		return "", fmt.Errorf("keysigner: unsupported network: %s", network)
	}
}

func (s *ECDSASigner) EthAddress() common.Address {
	return ethcrypto.PubkeyToAddress(*s.pubKey)
}

func (s *ECDSASigner) TronAddress() tronaddr.Address {
	return tronaddr.PubkeyToAddress(*s.pubKey)
}

func (s *ECDSASigner) CosmosAddress() cosmostypes.AccAddress {
	pubBytes := ethcrypto.FromECDSAPub(s.pubKey)
	sha := sha256.Sum256(pubBytes)
	return cosmostypes.AccAddress(sha[:])
}

// SignEthTx 实现 ETHSigner 接口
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

// SignTronTx 实现 TronSigner 接口
func (s *ECDSASigner) SignTronTx(ctx context.Context, tx *core.Transaction) (*core.Transaction, error) {
	return transaction.SignTransactionECDSA(tx, s.priKey)
}

// CosmosPubKey 实现 CosmosSigner 接口
func (s *ECDSASigner) CosmosPubKey() cryptotypes.PubKey {
	pubBytes := ethcrypto.FromECDSAPub(s.pubKey)

	return &secp256k1.PubKey{Key: pubBytes}
}

// SignCosmosTx 实现 CosmosSigner 接口
func (s *ECDSASigner) SignCosmosTx(ctx context.Context, data []byte) ([]byte, error) {
	sum := sha256.Sum256(data)
	digest := sum[:]

	signature, err := crypto.Sign(digest, s.priKey)
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign cosmos tx: %w", err)
	}

	return signature, nil
}

func (s *ECDSASigner) Close() error {
	return nil
}
