package builder

import (
	"fmt"
	"math/big"
	"time"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/chain/bsc"
	"github.com/st-chain/me-bridge/chain/tron"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
	"github.com/st-chain/me-bridge/relay"
	sign "github.com/st-chain/me-bridge/signer"
)

func GetChainBuilder(networkName string) (infra.ChainBuilder, error) {
	switch networkName {
	case "bsc":
		return BscBuilder, nil
	case "tron":
		return TronBuilder, nil
	// case "meta":
	// 	return NewMetaClientWithConfig, nil
	default:
		return nil, fmt.Errorf("unsupported network type: %s", networkName)
	}
}

func BscBuilder(client chain.Client, conf config.EndpointConfig) (relay.Listener, relay.Executor, error) {
	BscClient, ok := client.(*bsc.Client)
	if !ok {
		return nil, nil, fmt.Errorf("invalid client type for BSC")
	}

	// 创建监听器
	listener := bsc.NewEventListener(BscClient, conf.ContractAddr)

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
	txTrackr := chain.NewTxTracker(client, time.Duration(conf.MaxWaitingTime))

	executor := bsc.NewTransactionExecutor(
		BscClient,
		conf.ContractAddr,
		ethSigner,
		minBalance,
		maxGasPrice,
		feeCalculator,
		txTrackr,
	)

	return listener, executor, err
}

func TronBuilder(client chain.Client, conf config.EndpointConfig) (relay.Listener, relay.Executor, error) {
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
	txTrackr := chain.NewTxTracker(client, time.Duration(conf.MaxWaitingTime))

	executor := tron.NewTransactionExecutor(
		tronClient,
		conf.ContractAddr,
		tronSigner,
		feeCalculator,
		txTrackr,
	)

	return listener, executor, err
}
