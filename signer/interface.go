package signer

import (
	"context"
	"math/big"

	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
)

// Signer 定义了签名器的通用接口
type Signer interface {
	// SignData 使用签名器对任意数据进行签名
	SignData(ctx context.Context, data []byte) ([]byte, error)

	// Close 关闭签名器并清理资源
	Close() error
}

type Verifier interface {
	// VerifyData 使用签名器验证数据和签名的有效性
	VerifyData(ctx context.Context, data []byte, signature []byte) (bool, error)
}

// ETHSigner 定义 ETH 体系区块链（Ethereum/BSC 等）的签名器
type ETHSigner interface {
	Signer

	// EthAddress 返回签名器在 Ethereum 网络上的地址
	EthAddress() common.Address

	// EthPublicKey 返回签名器在 Ethereum 网络上的公钥
	EthPublicKey() []byte

	// SignEthTx 使用签名器对 Ethereum 交易进行签名
	SignEthTx(ctx context.Context, tx *ethtypes.Transaction, chainID *big.Int) (*ethtypes.Transaction, error)

	// SignEthData 使用签名器对 Ethereum 数据进行签名
	SignEthData(ctx context.Context, data []byte) ([]byte, error)
}

// TronSigner 定义 Tron 体系区块链的签名器
type TronSigner interface {
	Signer

	// TronAddress 返回签名器在 Tron 网络上的地址
	TronAddress() address.Address

	// TronPublicKey 返回签名器在 Tron 网络上的公钥
	TronPublicKey() []byte

	// SignTronTx 使用签名器对 Tron 交易进行签名
	SignTronTx(ctx context.Context, tx *core.Transaction) (*core.Transaction, error)

	// SignTronData 使用签名器对 Tron 数据进行签名
	SignTronData(ctx context.Context, data []byte) ([]byte, error)
}

// CosmosSigner 定义 cosmos 体系区块链（Cosmos/Meta 等）的签名器
type CosmosSigner interface {
	Signer

	// CosmosAddress 返回签名器在 Cosmos 网络上的地址
	CosmosAddress() cosmostypes.AccAddress

	// CosmosPublicKey 返回签名器在 Cosmos 网络上的公钥
	CosmosPubKey() cryptotypes.PubKey

	// SignCosmosTx 使用签名器对 Cosmos 交易进行签名
	SignCosmosTx(ctx context.Context, signDoc *tx.SignDoc) ([]byte, error)

	// SignCosmosData 使用签名器对 Cosmos 数据进行签名
	SignCosmosData(ctx context.Context, data []byte) ([]byte, error)
}

// CosethSigner 定义了在 Cosmos 网络上使用的 EVM 签名器
type CosethSigner interface {
	Signer

	// CosethAddress 返回 EVM 签名器在 Cosmos 网络上的地址
	CosethAddress() cosmostypes.AccAddress

	// CosethPubKey 返回 EVM 签名器在 Cosmos 网络上的公钥
	CosethPubKey() cryptotypes.PubKey

	// SignCosethTx 使用 EVM 签名器对 Cosmos 交易进行签名
	SignCosethTx(ctx context.Context, signDoc *tx.SignDoc) ([]byte, error)

	// SignCosethData 使用 EVM 签名器对数据进行签名
	SignCosethData(ctx context.Context, data []byte) ([]byte, error)
}
