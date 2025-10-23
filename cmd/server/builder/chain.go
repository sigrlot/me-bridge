package builder

import (
	"fmt"
	"math/big"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/chain/bsc"
	"github.com/st-chain/me-bridge/chain/tron"
	"github.com/st-chain/me-bridge/config"
)

func NewClientWithConfig(network config.NetworkConfig, client config.ClientConfig) (chain.Client, error) {
	switch network.Name {
	case "bsc":
		return NewBSCClientWithConfig(network, client)
	case "tron":
		return NewTronClientWithConfig(network, client)
	// case "meta":
	// 	return NewMetaClientWithConfig(network, client)
	default:
		return nil, fmt.Errorf("unsupported network type: %s", network.Name)
	}
}

func NewBSCClientWithConfig(network config.NetworkConfig, client config.ClientConfig) (*bsc.Client, error) {
	chainId, ok := new(big.Int).SetString(network.ChainID, 10)
	if !ok {
		return nil, fmt.Errorf("invalid chain ID: %s", network.ChainID)
	}

	return bsc.NewClient(chainId, client.RPCURL, client.WSURL), nil
}

func NewTronClientWithConfig(network config.NetworkConfig, client config.ClientConfig) (*tron.Client, error) {
	chainId, ok := new(big.Int).SetString(network.ChainID, 10)
	if !ok {
		return nil, fmt.Errorf("invalid chain ID: %s", network.ChainID)
	}

	return tron.NewClient(chainId, client.RPCURL), nil
}

// func NewMetaClientWithConfig(network config.NetworkConfig, client config.ClientConfig) (meta.Client, error) {
// 	return nil, nil
// }
