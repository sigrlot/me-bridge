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
	"github.com/st-chain/me-bridge/oracle/price"
	"github.com/st-chain/me-bridge/relayer"
	sign "github.com/st-chain/me-bridge/signer"
)

// ClientFactory 使用网络配置和客户端配置创建客户端
func ClientFactory(endpointConf *config.EndpointConfig, conf *config.ClientConfig, bridgeInfo *meta.BridgeInfo) (infra.Node, error) {
	switch endpointConf.Network {
	case "bsc":
		return NewBSCClientWithConfig(endpointConf, conf)
	case "tron":
		return NewTronClientWithConfig(endpointConf, conf)
	case "meta":
		return NewMetaClientWithConfig(endpointConf, conf, bridgeInfo)
	default:
		return nil, fmt.Errorf("unsupported network type: %s", endpointConf.Network)
	}
}

// ClientBuilderFactory 获取指定网络的客户端构建器
func ClientBuilderFactory(network string) (infra.ClientBuilder, error) {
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
func NewBSCClientWithConfig(endpointConf *config.EndpointConfig, conf *config.ClientConfig) (*bsc.Client, error) {
	chainID, ok := new(big.Int).SetString(endpointConf.ChainID, 10)
	if !ok {
		return nil, fmt.Errorf("invalid chain ID: %s", chainID.String())
	}

	client := bsc.NewClient(
		conf.Name,
		endpointConf.Network,
		chainID,
		conf.RPCURL,
		endpointConf.ContractAddr,
		endpointConf.MaxGasPrice,
		time.Duration(endpointConf.Timeout)*time.Second,
	)

	return client, nil
}

// NewBSCBuilderWithConfig 使用配置创建BSC监听器和执行器
func NewBSCBuilderWithConfig(client infra.Node, oracle price.Oracle, conf *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
	BSCClient, ok := client.(*bsc.Client)
	if !ok {
		return nil, nil, fmt.Errorf("invalid client type for BSC, actual type: %T", client)
	}

	// 创建监听器
	listener := bsc.NewEventListener(BSCClient, uint64(conf.Parse.ConfirmBlocks), conf.Parse.ParseInterval, conf.Parse.IsIgnoreError)

	// 创建执行器
	signer, err := SignerFactory(conf.Type, conf.Signer)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create signer: %w", err)
	}
	ethSigner, ok := signer.(sign.ETHSigner)
	if !ok {
		return nil, nil, fmt.Errorf("invalid signer type")
	}
	minBalance := big.NewInt(0)
	if conf.MinBalance != "" {
		minBalance, ok = new(big.Int).SetString(conf.MinBalance, 10)
		if !ok {
			return nil, nil, fmt.Errorf("invalid min balance: %s", conf.MinBalance)
		}
	}
	feeCalculator, err := NewFeeCalculatorFromConfig(oracle, conf.FeeCalculator)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create fee calculator: %w", err)
	}
	txTrackr := chain.NewTxTracker(conf.Network, BSCClient, time.Duration(conf.MaxTxWaitTime)*time.Second)

	executor := bsc.NewTransactionExecutor(
		BSCClient,
		ethSigner,
		minBalance,
		feeCalculator,
		txTrackr,
	)

	return listener, executor, nil
}

// NewTronClientWithConfig 使用配置创建Tron客户端
func NewTronClientWithConfig(endpointConf *config.EndpointConfig, conf *config.ClientConfig) (*tron.Client, error) {
	chainId, ok := new(big.Int).SetString(endpointConf.ChainID, 10)
	if !ok {
		return nil, fmt.Errorf("invalid chain ID: %s", endpointConf.ChainID)
	}

	return tron.NewClient(
		conf.Name,
		endpointConf.Network,
		chainId,
		conf.RPCURL,
		conf.GRPCURL,
		endpointConf.ContractAddr,
		time.Duration(endpointConf.Timeout)*time.Second,
	), nil
}

// NewTronBuilderWithConfig 使用配置创建Tron监听器和执行器
func NewTronBuilderWithConfig(client infra.Node, oracle price.Oracle, conf *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
	tronClient, ok := client.(*tron.Client)
	if !ok {
		return nil, nil, fmt.Errorf("invalid client type for Tron")
	}

	// 创建监听器
	listener := tron.NewEventListener(tronClient, uint64(conf.Parse.ConfirmBlocks), conf.Parse.ParseInterval, conf.Parse.IsIgnoreError)

	// 创建执行器
	signer, err := SignerFactory(conf.Type, conf.Signer)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create signer: %w", err)
	}
	tronSigner, ok := signer.(sign.TronSigner)
	if !ok {
		return nil, nil, fmt.Errorf("invalid signer type")
	}

	feeCalculator, err := NewFeeCalculatorFromConfig(oracle, conf.FeeCalculator)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create fee calculator: %w", err)
	}

	minBalance := big.NewInt(0)
	if conf.MinBalance != "" {
		minBalance, ok = new(big.Int).SetString(conf.MinBalance, 10)
		if !ok {
			return nil, nil, fmt.Errorf("invalid min balance: %s", conf.MinBalance)
		}
	}

	txTrackr := chain.NewTxTracker(conf.Network, tronClient, time.Duration(conf.MaxTxWaitTime)*time.Second)

	executor := tron.NewTransactionExecutor(
		tronClient,
		tronSigner,
		minBalance,
		feeCalculator,
		txTrackr,
	)

	return listener, executor, nil
}

// NewMetaClientWithConfig 使用配置创建Meta客户端
func NewMetaClientWithConfig(endpointConf *config.EndpointConfig, conf *config.ClientConfig, bridgeInfo *meta.BridgeInfo) (*meta.Client, error) {
	return meta.NewClient(
		bridgeInfo,
		conf.Name,
		endpointConf.Network,
		endpointConf.ChainID,
		conf.GRPCURL,
		conf.RPCURL,
		time.Duration(endpointConf.Timeout)*time.Second,
	), nil
}

// NewMetaBuilderWithConfig 使用配置创建Meta监听器和执行器
func NewMetaBuilderWithConfig(client infra.Node, oracle price.Oracle, conf *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
	metaClient, ok := client.(*meta.Client)
	if !ok {
		return nil, nil, fmt.Errorf("invalid client type for Meta")
	}

	listener := meta.NewEventListener(metaClient, uint64(conf.Parse.ConfirmBlocks), conf.Parse.ParseInterval, conf.Parse.IsIgnoreError)

	signer, err := SignerFactory(conf.Type, conf.Signer)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create signer: %w", err)
	}
	cosethSigner, ok := signer.(sign.CosethSigner)
	if !ok {
		return nil, nil, fmt.Errorf("invalid signer type")
	}

	minBalance, ok := new(big.Int).SetString(conf.MinBalance, 10)
	if !ok {
		return nil, nil, fmt.Errorf("invalid min balance: %s", conf.MinBalance)
	}
	maxGasPrice := big.NewInt(int64(conf.MaxGasPrice))

	feeCalculator, err := NewFeeCalculatorFromConfig(oracle, conf.FeeCalculator)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create fee calculator: %w", err)
	}
	txTrackr := chain.NewTxTracker(conf.Network, metaClient, time.Duration(conf.MaxTxWaitTime)*time.Second)

	executor := meta.NewTransactionExecutor(
		metaClient,
		cosethSigner,
		minBalance,
		maxGasPrice,
		feeCalculator,
		txTrackr,
	)

	return listener, executor, nil
}
