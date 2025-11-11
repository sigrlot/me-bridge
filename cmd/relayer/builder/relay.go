package builder

import (
	"fmt"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
	"github.com/st-chain/me-bridge/relayer"
)

// NewRelayWithConfig 使用配置创建跨链桥
func NewRelayWithConfig(conf *config.RelayConfig) (*relayer.Relayer, error) {
	// 创建错误通道，用于接收端点错误
	errCh := make(chan error)

	// 创建源端点
	source, err := NewEndpointWithConfig(conf.Source, errCh)
	if err != nil {
		return nil, err
	}

	// 创建目标端点
	target, err := NewEndpointWithConfig(conf.Target, errCh)
	if err != nil {
		return nil, err
	}

	return relayer.NewRelayer(conf.Name, source, target), nil
}

// NewEndpointWithConfig 使用配置创建端点
func NewEndpointWithConfig(conf *config.EndpointConfig, errChan chan error) (*infra.Endpoint, error) {
	// 创建客户端列表
	clients := []infra.Node{}
	for _, clientConf := range conf.Clients {
		// 创建客户端
		client, err := ClientFactor(conf, clientConf)
		if err != nil {
			return nil, fmt.Errorf("failed to create client %s: %w", clientConf.Name, err)
		}
		// 初始化客户端
		if err := client.Init(); err != nil {
			return nil, fmt.Errorf("failed to initialize client %s: %w", clientConf.Name, err)
		}

		clients = append(clients, client)
	}

	// 获取构建器，用于根据客户端构建监听器和执行器
	builder, err := ClientBuilderFactor(conf.Network)
	if err != nil {
		return nil, fmt.Errorf("failed to get client builder for network %s: %w", conf.Network, err)
	}

	// 创建集群，以保证客户端的可用性
	cluster := infra.NewBaseCluster(clients, 30, conf.MaxHeightLag, errChan)

	return infra.NewEndpoint(cluster, conf, builder), nil
}
