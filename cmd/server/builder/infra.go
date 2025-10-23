package builder

import (
	"fmt"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
)

func NewEndpointWithConfig(conf config.EndpointConfig, cluster *infra.Cluster) (*infra.Endpoint, error) {
	builder, err := GetChainBuilder(conf.Network)
	if err != nil {
		return nil, fmt.Errorf("failed to get chain builder for network %s: %v", conf.Network, err)
	}

	return infra.NewEndpoint(cluster, conf, builder), nil
}

// NewClusterWithConfig 根据网络配置创建客户端集群
func NewClusterWithConfig(conf config.NetworkConfig) (*infra.Cluster, error) {
	clients := []chain.Client{}

	for _, clientCfg := range conf.Clients {

		client, err := ClientFactor(conf, clientCfg)
		if err != nil {
			return nil, fmt.Errorf("failed to create client %s: %w", clientCfg.Name, err)
		}

		clients = append(clients, client)
	}

	return infra.NewCluster(clients, 0), nil
}
