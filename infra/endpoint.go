package infra

import (
	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/relay"
)

type ChainFactory func(client chain.Client, config config.EndpointConfig) (relay.Listener, relay.Executor, error)

type Endpoint struct {
	cluster cluster
	config  config.EndpointConfig
	factory ChainFactory
}

func NewEndpoint(cluster cluster, config config.EndpointConfig, factory ChainFactory) *Endpoint {
	return &Endpoint{
		cluster: cluster,
		config:  config,
		factory: factory,
	}
}

func (e *Endpoint) Best() (relay.Listener, relay.Executor, error) {
	return e.factory(e.cluster.RandomBest(), e.config)
}
