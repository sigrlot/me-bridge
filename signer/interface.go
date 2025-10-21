package signer

import (
	"context"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
)

// Signer 定义了签名器的通用接口
type Signer interface {
	Address() string
	// Close 关闭签名器并清理资源
	Close() error
}

// ETHSigner 定义 ETH 体系区块链（Ethereum/BSC 等）的签名器
type ETHSigner interface {
	Signer
	EthAddress() common.Address
	// EthPublicKey() string
	SignEthTx(ctx context.Context, tx *types.Transaction, chainID *big.Int) (*types.Transaction, error)
}

// TronSigner 定义 Tron 体系区块链的签名器
type TronSigner interface {
	Signer
	TronAddress() address.Address
	// TronPublicKey() string
	SignTronTx(ctx context.Context, tx *core.Transaction) (*core.Transaction, error)
}

// CosmosSigner 定义 cosmos 体系区块链（Cosmos/Meta 等）的签名器
type CosmosSigner interface {
	Signer
	CosmosAddress() string
	// CosmosPublicKey() string
	SignCosmosTx(ctx context.Context, rawTx []byte) ([]byte, error)
}
