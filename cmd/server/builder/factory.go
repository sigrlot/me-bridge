package config

import (
	"fmt"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/config/builder"
	"github.com/st-chain/me-bridge/infra"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/server"
)

// NewServerWithConfig 根据配置创建服务器
func NewServerWithConfig(config *ServerConfig) (*server.Server, error) {
	// 创建集群
	clusters := make(map[string]*infra.Cluster)
	for _, networkCfg := range config.Networks {
		cluster, err := NewClusterWithConfig(networkCfg)
		if err != nil {
			return nil, fmt.Errorf("failed to create cluster for network %s: %w", networkCfg.Name, err)
		}
		clusters[networkCfg.Name] = cluster
	}

	// 创建中继器
	relays := make(map[string]*relay.Relay)
	for _, relayConfig := range config.Relays {
		relay, err := NewRelayWithConfig(relayConfig, clusters)
		if err != nil {
			return nil, fmt.Errorf("failed to create relay %s: %w", relayConfig.Name, err)
		}
		relays[relayConfig.Name] = relay
	}

	return server.NewServer(relays), nil
}

// NewClusterWithConfig 根据网络配置创建客户端集群
func NewClusterWithConfig(config NetworkConfig) (*infra.Cluster, error) {
	clients := []chain.Client{}

	for _, clientCfg := range config.Clients {

		client, err := builder.NewClientWithConfig(config, clientCfg)
		if err != nil {
			return nil, fmt.Errorf("failed to create client %s: %w", clientCfg.Name, err)
		}

		clients = append(clients, client)
	}

	return infra.NewCluster(clients, 0), nil
}

func NewRelayWithConfig(config RelayConfig, clusters map[string]*infra.Cluster) (*relay.Relay, error) {
	source := infra.NewEndpoint(clusters[config.Source.Network], config.Source, infra.NewChainFactory(clusters[config.Source.Network]))
	target := infra.NewEndpoint(clusters[config.Target.Network], config.Target, infra.NewChainFactory(clusters[config.Target.Network]))

	return relay.NewRelay(source, target)
}
