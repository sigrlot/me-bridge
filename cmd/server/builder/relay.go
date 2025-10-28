package builder

import (
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/infra"
)

// NewRelayWithConfig 使用配置创建跨链桥
func NewRelayWithConfig(clusters map[string]*infra.Cluster, conf config.RelayConfig) (*relayer.Relay, error) {
	source, err := NewEndpointWithConfig(clusters[conf.Source.Network], conf.Source)
	if err != nil {
		return nil, err
	}

	target, err := NewEndpointWithConfig(clusters[conf.Target.Network], conf.Target)
	if err != nil {
		return nil, err
	}

	return relayer.NewRelay(conf.Name, source, target), nil
}
