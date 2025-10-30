package builder

import (
	"fmt"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
	"github.com/st-chain/me-bridge/server"
)

// NewServerWithConfig 使用配置创建服务器
func NewServerWithConfig(conf *config.ServerConfig) (*server.Server, error) {
	// 使用配置创建节点集群
	// TODO: 更改创建方式，不使用预先准备的集群，避免不同relay使用冲突
	clusters := make(map[string]*infra.Cluster)
	for _, networkConf := range conf.Networks {
		cluster, err := NewClusterWithConfig(networkConf)
		if err != nil {
			return nil, fmt.Errorf("failed to create cluster for network %s: %w", networkConf.Name, err)
		}
		clusters[networkConf.Name] = cluster
	}

	// 使用配置创建跨链桥组
	relays := make(map[string]*relayer.Relay)
	for _, relayConf := range conf.Relays {
		rly, err := NewRelayWithConfig(clusters, relayConf)
		if err != nil {
			return nil, fmt.Errorf("failed to create relay %s: %w", relayConf.Name, err)
		}
		relays[relayConf.Name] = rly
	}

	return server.NewServer(relays), nil
}
