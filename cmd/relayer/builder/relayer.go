package builder

import (
	"fmt"

	"github.com/st-chain/me-bridge/chain/meta"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
	"github.com/st-chain/me-bridge/relayer"
	sign "github.com/st-chain/me-bridge/signer"
)

// NewRelayWithConfig 使用配置创建跨链桥
func NewRelayWithConfig(conf *config.RelayConfig) (*relayer.Relayer, error) {
	// 创建错误通道，用于接收端点错误
	errCh := make(chan error)

	// 获取中继器地址（meta侧）
	signer, err := SignerFactory(conf.Target.Type, conf.Target.Signer)
	if err != nil {
		return nil, fmt.Errorf("failed to create signer for source endpoint: %w", err)
	}
	cosethSigner := signer.(sign.CosethSigner)
	relayerAddress := cosethSigner.CosethAddress().String()

	// 创建桥信息
	bridgeInfo := &meta.BridgeInfo{
		GravityId:      conf.GravityId,
		RelayerAddress: relayerAddress,
		RemoteNetwork:  conf.Source.Network,
		RemoteChainID:  conf.Source.ChainID,
		RemoteContract: conf.Source.ContractAddr,
	}

	// 创建源端点
	source, err := NewEndpointWithConfig(bridgeInfo, conf.Source, errCh)
	if err != nil {
		return nil, fmt.Errorf("failed to create source endpoint: %w", err)
	}

	// 创建目标端点
	target, err := NewEndpointWithConfig(bridgeInfo, conf.Target, errCh)
	if err != nil {
		return nil, fmt.Errorf("failed to create target endpoint: %w", err)
	}

	return relayer.NewRelayer(conf.Name, conf.Tokens, source, target), nil
}

// NewEndpointWithConfig 使用配置创建端点
func NewEndpointWithConfig(bridgeInfo *meta.BridgeInfo, conf *config.EndpointConfig, errChan chan error) (*infra.Endpoint, error) {
	// 创建客户端列表
	clients := []infra.Node{}
	for _, clientConf := range conf.Clients {
		// 创建客户端
		client, err := ClientFactory(conf, clientConf, bridgeInfo)
		if err != nil {
			return nil, fmt.Errorf("failed to create client %s: %w", clientConf.Name, err)
		}

		clients = append(clients, client)
	}

	// 获取构建器，用于根据客户端构建监听器和执行器
	builder, err := ClientBuilderFactory(conf.Network)
	if err != nil {
		return nil, fmt.Errorf("failed to get client builder for network %s: %w", conf.Network, err)
	}

	// 创建集群，以保证客户端的可用性
	cluster := infra.NewBaseCluster(conf.Network, clients, 30, conf.MaxHeightLag, errChan)

	return infra.NewEndpoint(cluster, conf, builder), nil
}
