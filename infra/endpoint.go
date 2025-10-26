package infra

import (
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/relay"
)

// ClientBuilder 定义了用于创建监听器和执行器的函数
type ClientBuilder func(client Node, conf config.EndpointConfig) (relay.Listener, relay.Executor, error)

// Endpoint 代表一个网络端点，包含监听器和执行器
type Endpoint struct {
	cluster cluster
	config  config.EndpointConfig
	builder ClientBuilder

	currentListener relay.Listener
	currentExecutor relay.Executor
}

// NewEndpoint 使用配置创建新的端点，并支持灵活的从集群中获取客户端
func NewEndpoint(clus cluster, conf config.EndpointConfig, builder ClientBuilder) *Endpoint {
	return &Endpoint{
		cluster: clus,
		config:  conf,
		builder: builder,
	}
}

// Refresh 刷新端点的监听器和执行器
func (e *Endpoint) Refresh() (err error) {
	e.currentListener, e.currentExecutor, err = e.builder(e.cluster.RandomBest(), e.config)
	if err != nil {
		return err
	}
	return nil
}

// Listener 获取当前监听器
func (e *Endpoint) Listener() relay.Listener {
	return e.currentListener
}

// Executor 获取当前执行器
func (e *Endpoint) Executor() relay.Executor {
	return e.currentExecutor
}
