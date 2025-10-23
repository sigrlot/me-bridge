package builder

import (
	"fmt"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/server"
)

// NewServerWithConfig 根据配置创建服务器
func NewServerWithConfig(conf *config.ServerConfig) (*server.Server, error) {
	// 创建集群
	clusters := make(map[string]*infra.Cluster)
	for _, networkCfg := range conf.Networks {
		cluster, err := NewClusterWithConfig(networkCfg)
		if err != nil {
			return nil, fmt.Errorf("failed to create cluster for network %s: %w", networkCfg.Name, err)
		}
		clusters[networkCfg.Name] = cluster
	}

	// 创建中继器
	relays := make(map[string]*relay.Relay)
	for _, relayConfig := range conf.Relays {
		rly, err := NewRelayWithConfig(relayConfig, clusters)
		if err != nil {
			return nil, fmt.Errorf("failed to create relay %s: %w", relayConfig.Name, err)
		}
		relays[relayConfig.Name] = rly
	}

	return server.NewServer(relays), nil
}
