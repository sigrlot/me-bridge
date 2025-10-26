package builder

import (
	"fmt"
	"math/big"
	"time"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/chain/bsc"
	"github.com/st-chain/me-bridge/chain/meta"
	"github.com/st-chain/me-bridge/chain/tron"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
	"github.com/st-chain/me-bridge/relay"
	sign "github.com/st-chain/me-bridge/signer"
)

// ClientFactor 使用网络配置和客户端配置创建客户端
func ClientFactor(network config.NetworkConfig, conf config.ClientConfig) (infra.Node, error) {
	switch network.Name {
	case "bsc":
		return NewBSCClientWithConfig(network, conf)
	case "tron":
		return NewTronClientWithConfig(network, conf)
	case "meta":
		return NewMetaClientWithConfig(network, conf)
	default:
		return nil, fmt.Errorf("unsupported network type: %s", network.Name)
	}
}

// ClientBuilderFactor 获取指定网络的客户端构建器
func ClientBuilderFactor(network string) (infra.ClientBuilder, error) {
	switch network {
	case "bsc":
		return NewBSCBuilderWithConfig, nil
	case "tron":
		return NewTronBuilderWithConfig, nil
	case "meta":
		return NewMetaBuilderWithConfig, nil
	default:
		return nil, fmt.Errorf("unsupported network type: %s", network)
	}
}

// NewBSCClientWithConfig 使用配置创建BSC客户端
func NewBSCClientWithConfig(network config.NetworkConfig, client config.ClientConfig) (*bsc.Client, error) {
	chainId, ok := new(big.Int).SetString(network.ChainID, 10)
	if !ok {
		return nil, fmt.Errorf("invalid chain ID: %s", network.ChainID)
	}

	return bsc.NewClient(chainId, client.RPCURL, client.WSURL), nil
}

// NewBSCBuilderWithConfig 使用配置创建BSC监听器和执行器
func NewBSCBuilderWithConfig(client infra.Node, conf config.EndpointConfig) (relay.Listener, relay.Executor, error) {
	BSCClient, ok := client.(*bsc.Client)
	if !ok {
		return nil, nil, fmt.Errorf("invalid client type for BSC")
	}

	// 创建监听器
	listener := bsc.NewEventListener(BSCClient, conf.ContractAddr)

	// 创建执行器
	signer, err := SignerFactory(conf.Signer)
	ethSigner, ok := signer.(sign.ETHSigner)
	if !ok {
		return nil, nil, fmt.Errorf("invalid signer type")
	}
	minBalance, ok := new(big.Int).SetString(conf.MinBalance, 10)
	if !ok {
		return nil, nil, fmt.Errorf("invalid min balance: %s", conf.MinBalance)
	}
	maxGasPrice, ok := new(big.Int).SetString(conf.MaxGasPrice, 10)
	if !ok {
		return nil, nil, fmt.Errorf("invalid max gas price: %s", conf.MaxGasPrice)
	}
	feeCalculator, err := FeeCalculatorFactory(conf.FeeCalculator)
	if err != nil {
		return nil, nil, err
	}
	txTrackr := chain.NewTxTracker(BSCClient, time.Duration(conf.MaxWaitingTime))

	executor := bsc.NewTransactionExecutor(
		BSCClient,
		conf.ContractAddr,
		ethSigner,
		minBalance,
		maxGasPrice,
		feeCalculator,
		txTrackr,
	)

	return listener, executor, err
}

// NewTronClientWithConfig 使用配置创建Tron客户端
func NewTronClientWithConfig(network config.NetworkConfig, client config.ClientConfig) (*tron.Client, error) {
	chainId, ok := new(big.Int).SetString(network.ChainID, 10)
	if !ok {
		return nil, fmt.Errorf("invalid chain ID: %s", network.ChainID)
	}

	return tron.NewClient(chainId, client.RPCURL), nil
}

// NewTronBuilderWithConfig 使用配置创建Tron监听器和执行器
func NewTronBuilderWithConfig(client infra.Node, conf config.EndpointConfig) (relay.Listener, relay.Executor, error) {
	tronClient, ok := client.(*tron.Client)
	if !ok {
		return nil, nil, fmt.Errorf("invalid client type for Tron")
	}

	// 创建监听器
	listener := tron.NewEventListener(tronClient, conf.ContractAddr)

	// 创建执行器
	signer, err := SignerFactory(conf.Signer)
	tronSigner, ok := signer.(sign.TronSigner)
	if !ok {
		return nil, nil, fmt.Errorf("invalid signer type")
	}
	feeCalculator, err := FeeCalculatorFactory(conf.FeeCalculator)
	if err != nil {
		return nil, nil, err
	}
	txTrackr := chain.NewTxTracker(tronClient, time.Duration(conf.MaxWaitingTime))

	executor := tron.NewTransactionExecutor(
		tronClient,
		conf.ContractAddr,
		tronSigner,
		feeCalculator,
		txTrackr,
	)

	return listener, executor, err
}

// NewMetaClientWithConfig 使用配置创建Meta客户端
func NewMetaClientWithConfig(network config.NetworkConfig, client config.ClientConfig) (*meta.Client, error) {
	return nil, nil
}

// NewMetaBuilderWithConfig 使用配置创建Meta监听器和执行器
func NewMetaBuilderWithConfig(client infra.Node, conf config.EndpointConfig) (relay.Listener, relay.Executor, error) {
	return nil, nil, nil
}
