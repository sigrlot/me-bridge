package infra

import (
	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/relay"
)

type ChainBuilder func(client chain.Client, conf config.EndpointConfig) (relay.Listener, relay.Executor, error)

type Endpoint struct {
	cluster cluster
	config  config.EndpointConfig
	builder ChainBuilder
}

func NewEndpoint(clus cluster, conf config.EndpointConfig, builder ChainBuilder) *Endpoint {
	return &Endpoint{
		cluster: clus,
		config:  conf,
		builder: builder,
	}
}

func (e *Endpoint) Best() (relay.Listener, relay.Executor, error) {
	return e.builder(e.cluster.RandomBest(), e.config)
}
