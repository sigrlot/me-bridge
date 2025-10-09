package config

import (
	"time"

	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/server"
)

// Clusters stores clients for different networks
var Clusters map[string]*chain.Cluster

// ClusterProvider retrieves a client by network name
func ClusterProvider(name string) *chain.Cluster {
	if cluster, exists := Clusters[name]; exists {
		return cluster
	}
	return nil
}

// NewEndpointWithConfig builds a client based on network type
func NewEndpointWithConfig(network string, config ClientConfig) relay.Endpoint {
	switch network {
	case "ethereum":
		// TODO: 实现以太坊客户端
		return nil // 暂时返回 nil
	case "binance":
		// TODO: 实现 BSC 客户端
		return nil // 暂时返回 nil
	case "tron":
		// TODO: 实现 Tron 客户端
		return nil // 暂时返回 nil
	}
	panic("unsupported network")
}

// NewEndpointsWithConfig creates endpoints for a given network configuration
func NewEndpointsWithConfig(network string, configs []ClientConfig) []relay.Endpoint {
	var endpoints []relay.Endpoint
	for _, cfg := range configs {
		endpoint := NewEndpointWithConfig(network, cfg)
		endpoints = append(endpoints, endpoint)
	}

	return endpoints
}

func NewClusterWithConfig(network NetworkConfig) *chain.Cluster {
	if Clusters == nil {
		Clusters = make(map[string]*chain.Cluster)
	}

	endpoints := NewEndpointsWithConfig(network.Name, network.ClientConfigs)
	return chain.NewCluster(endpoints, 30*time.Second)
}

func NewServerWithConfig(config ServerConfig) *server.Server {
	networks := make(map[string]*chain.Cluster)
	for _, netConfig := range config.Networks {
		networks[netConfig.Name] = NewClusterWithConfig(netConfig)
	}

	relays := make(map[string]*relay.Relay)
	for _, relayConfig := range config.Relays {
		relay := NewRelayWithConfig(relayConfig)
		relays[relayConfig.Name] = relay
	}

	return &server.Server{
		Relays: relays,
	}
}

func NewRelayWithConfig(config RelayConfig) *relay.Relay {
	source := NewInEndpointWithConfig(config.Source)
	target := NewOutEndpointWithConfig(config.Target)

	inTunnel := relay.NewInTunnel(source, target, nil, nil, nil)
	outTunnel := relay.NewOutTunnel(target, source, nil, nil, nil)

	return &relay.Relay{
		Source:    source,
		Target:    target,
		InTunnel:  inTunnel,
		OutTunnel: outTunnel,
	}
}

func NewInEndpointWithConfig(config EndpointConfig) relay.InEndpoint {
	return &chain.InCluster{
		Cluster: ClusterProvider(config.Network),
	}
}

func NewOutEndpointWithConfig(config EndpointConfig) relay.OutEndpoint {
	return &chain.OutCluster{
		Cluster: ClusterProvider(config.Network),
	}
}
