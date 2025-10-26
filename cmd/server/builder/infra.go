package builder

import (
	"fmt"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
)

// NewEndpointWithConfig 使用配置创建端点
func NewEndpointWithConfig(cluster *infra.Cluster, conf config.EndpointConfig) (*infra.Endpoint, error) {
	builder, err := ClientBuilderFactor(conf.Network)
	if err != nil {
		return nil, fmt.Errorf("failed to get client builder for network %s: %v", conf.Network, err)
	}

	return infra.NewEndpoint(cluster, conf, builder), nil
}

// NewClusterWithConfig 使用配置创建集群
func NewClusterWithConfig(conf config.NetworkConfig) (*infra.Cluster, error) {
	clients := []infra.Node{}

	for _, clientCfg := range conf.Clients {
		client, err := ClientFactor(conf, clientCfg)
		if err != nil {
			return nil, fmt.Errorf("failed to create client %s: %w", clientCfg.Name, err)
		}
		clients = append(clients, client)
	}

	return infra.NewCluster(clients, 0), nil
}
