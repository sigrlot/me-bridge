package signer

import (
	"context"
	"math/big"

	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
)

// Signer 定义了签名器的通用接口
type Signer interface {
	// Address 返回签名器在指定网络上的地址
	Address(network string) string
	// Close 关闭签名器并清理资源
	Close() error
}

// ETHSigner 定义 ETH 体系区块链（Ethereum/BSC 等）的签名器
type ETHSigner interface {
	Signer
	EthAddress() common.Address
	// EthPublicKey() string
	SignEthTx(ctx context.Context, tx *ethtypes.Transaction, chainID *big.Int) (*ethtypes.Transaction, error)

	SignEthData(ctx context.Context, data []byte) ([]byte, error)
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
	CosmosAddress() cosmostypes.AccAddress
	CosmosPubKey() cryptotypes.PubKey
	// CosmosPublicKey() string
	SignCosmosTx(ctx context.Context, rawTx []byte) ([]byte, error)
}
