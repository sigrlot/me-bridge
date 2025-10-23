package builder

import (
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
	"github.com/st-chain/me-bridge/relay"
)

func NewRelayWithConfig(conf config.RelayConfig, clusters map[string]*infra.Cluster) (*relay.Relay, error) {
	source, err := NewEndpointWithConfig(conf.Source, clusters[conf.Source.Network])
	if err != nil {
		return nil, err
	}

	target, err := NewEndpointWithConfig(conf.Target, clusters[conf.Target.Network])
	if err != nil {
		return nil, err
	}

	// TODO: 添加名称
	return relay.NewRelay("", source, target), nil
}
