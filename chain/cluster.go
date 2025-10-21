package chain

import (
	"context"
	"math/big"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/types"
)

type Client interface {
	// LatestHeight 获取最新高度
	LatestHeight() *big.Int
}

// Cluster 管理一组区块链客户端，并提供"最佳"的当前客户端
type Cluster struct {
	mu      sync.RWMutex
	current relay.Endpoint

	endpoints       []relay.Endpoint
	monitorInterval time.Duration
	stopCh          chan struct{}

	errorHandler types.ErrorHandler
	logger       *log.Logger
}

// NewCluster 使用给定的客户端和监控间隔创建新的集群
func NewCluster(endpoints []relay.Endpoint, monitorInterval time.Duration) *Cluster {
	c := &Cluster{
		endpoints:       endpoints,
		monitorInterval: monitorInterval,
		stopCh:          make(chan struct{}),
		logger:          log.WithComponent("cluster"),
		errorHandler:    nil,
	}
	c.recomputeBest()
	return c
}

// Current 返回当前最佳客户端
func (c *Cluster) Current() relay.Endpoint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.current
}

// Endpoints 返回当前客户端列表的副本
func (c *Cluster) Endpoints() []relay.Endpoint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]relay.Endpoint, len(c.endpoints))
	copy(out, c.endpoints)
	return out
}

// SetEndpoints 替换客户端集合并重新计算最佳当前客户端
func (c *Cluster) SetEndpoints(clients []relay.Endpoint) {
	c.mu.Lock()
	c.endpoints = append([]relay.Endpoint(nil), clients...)
	c.mu.Unlock()
	c.recomputeBest()
}

func (c *Cluster) LatestHeight() int64 { return c.Current().LatestHeight() }

// func (c *Cluster) GetNonce(address string) uint64 { return c.Current().GetNonce(address) }

func (c *Cluster) GetInState() (uint64, uint64) { return c.Current().GetInState() }

func (c *Cluster) GetPerOutState() (uint64, uint64) { return c.Current().GetPerOutState() }

func (c *Cluster) GetBatchOutState() (uint64, uint64) { return c.Current().GetBatchOutState() }

// Start 开启后台监控并自动选择最新的客户端
func (c *Cluster) Start() error {
	if c.monitorInterval <= 0 {
		c.logger.Fatal("invalid monitor interval", map[string]any{"interval": c.monitorInterval})
	}

	go c.monitorLoop()

	return nil
}

// Stop 停止后台监控
func (c *Cluster) Stop() error {
	select {
	case <-c.stopCh:
	default:
		close(c.stopCh)
	}

	return nil
}

// monitorLoop 定期重新计算最佳客户端
func (c *Cluster) monitorLoop() {
	ticker := time.NewTicker(c.monitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			c.recomputeBest()
		case <-c.stopCh:
			return
		}
	}
}

// recomputeBest 选择具有最高块高的客户端
func (c *Cluster) recomputeBest() {
	c.mu.RLock()
	endpoints := append([]relay.Endpoint(nil), c.endpoints...)
	c.mu.RUnlock()

	if len(endpoints) == 0 {
		return
	}

	var (
		best       relay.Endpoint
		bestHeight int64 = -1
	)

	for _, endpoint := range endpoints {
		height := endpoint.LatestHeight()
		if height > bestHeight {
			bestHeight = height
			best = endpoint
		}
	}

	if bestHeight < 0 {
		// 没有找到有效的客户端
		c.logger.Warn("no healthy relay.Endpoint in cluster", nil)
		return
	}

	c.mu.Lock()
	c.current = best
	// TODO: 重新创建跨链桥业务订阅
	c.mu.Unlock()
}

// HandleError 处理集群级别的错误
func (c *Cluster) HandleError(ctx context.Context, err error, metadata map[string]interface{}) error {
	c.logger.Debug("cluster handling error", map[string]any{
		"error":    err.Error(),
		"metadata": metadata,
	})

	// TODO: 完成或删除
	return err
}

// InCluster 实现 relay.InEndpoint 接口。
type InCluster struct {
	*Cluster
}

func NewInCluster(inEndpoints []relay.InEndpoint, monitorInterval time.Duration) *InCluster {
	endpoints := make([]relay.Endpoint, len(inEndpoints))
	for i, endpoint := range inEndpoints {
		endpoints[i] = endpoint
	}

	return &InCluster{
		Cluster: NewCluster(endpoints, monitorInterval),
	}
}

func (c *InCluster) FilterInMsgs(fromHeight, toHeight uint64) ([]relay.SendInMsg, error) {
	return c.Current().(relay.InEndpoint).FilterInMsgs(fromHeight, toHeight)
}

func (c *InCluster) SubscribeToInMsgs(msgs chan relay.SendInMsg) error {
	return c.Current().(relay.InEndpoint).SubscribeToInMsgs(msgs)
}

func (c *InCluster) ProcessBatchOutMsgs(msgs <-chan relay.BatchOutMsg, feeCalculator relay.FeeCalculator, key signer.Signer) error {
	return c.Current().(relay.InEndpoint).ProcessBatchOutMsgs(msgs, feeCalculator, key)
}

// OutCluster 实现 relay.OutCluster 接口。
type OutCluster struct {
	*Cluster
}

func NewOutCluster(outEndpoints []relay.OutEndpoint, monitorInterval time.Duration) *OutCluster {
	endpoints := make([]relay.Endpoint, len(outEndpoints))
	for i, endpoint := range outEndpoints {
		endpoints[i] = endpoint
	}

	return &OutCluster{
		Cluster: NewCluster(endpoints, monitorInterval),
	}
}

func (c *OutCluster) ProcessInMsgs(msgs <-chan relay.SendInMsg, feeCalculator relay.FeeCalculator, key signer.Signer) error {
	return c.Current().(relay.OutEndpoint).ProcessInMsgs(msgs, feeCalculator, key)
}

func (c *OutCluster) FilterPerOutMsgs(fromHeight, toHeight uint64) ([]relay.PerOutMsg, error) {
	return c.Current().(relay.OutEndpoint).FilterPerOutMsgs(fromHeight, toHeight)
}

func (c *OutCluster) SubscribeToPerOutMsgs(msgs chan relay.PerOutMsg) error {
	return c.Current().(relay.OutEndpoint).SubscribeToPerOutMsgs(msgs)
}

func (c *OutCluster) ProcessPerOutMsgs(msgs <-chan relay.PerOutMsg, key signer.Signer) error {
	return c.Current().(relay.OutEndpoint).ProcessPerOutMsgs(msgs, key)
}

func (c *OutCluster) FilterBatchOutMsgs(fromHeight, toHeight uint64) ([]relay.BatchOutMsg, error) {
	return c.Current().(relay.OutEndpoint).FilterBatchOutMsgs(fromHeight, toHeight)
}

func (c *OutCluster) SubscribeToBatchOutMsgs(msgs chan relay.BatchOutMsg) error {
	return c.Current().(relay.OutEndpoint).SubscribeToBatchOutMsgs(msgs)
}
