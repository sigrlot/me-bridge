package chain

import (
	"context"
	"math/big"
	"math/rand"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/types"
)

type cluster interface {
	Current() Client
}

// Cluster 管理一组区块链客户端，并提供最佳的当前客户端
type Cluster struct {
	mu    sync.RWMutex
	bests []Client

	clients         []Client
	monitorInterval time.Duration
	stopCh          chan struct{}

	errorHandler types.ErrorHandler
	logger       *log.Logger
}

// NewCluster 使用给定的客户端和监控间隔创建新的集群
func NewCluster(clients []Client, monitorInterval time.Duration) *Cluster {
	c := &Cluster{
		clients:         clients,
		monitorInterval: monitorInterval,
		stopCh:          make(chan struct{}),
		logger:          log.WithComponent("cluster"),
		errorHandler:    nil,
	}
	c.RecomputeBest()
	return c
}

// RandomBest 返回随机最佳客户端
func (c *Cluster) RandomBest() Client {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.bests) == 0 {
		return nil
	}

	idx := rand.Intn(len(c.bests))
	return c.bests[idx]
}

// Clients 返回当前客户端列表的副本
func (c *Cluster) Clients() []Client {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Client, len(c.clients))
	copy(out, c.clients)
	return out
}

// SetClients 替换客户端集合并重新计算最佳当前客户端
func (c *Cluster) SetClients(clients []Client) {
	c.mu.Lock()
	c.clients = append([]Client(nil), clients...)
	c.mu.Unlock()
	c.RecomputeBest()
}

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
	clients := append([]Client(nil), c.clients...)
	c.mu.RUnlock()

	if len(clients) == 0 {
		return
	}

	var (
		bests      []Client
		bestHeight = big.NewInt(0)
	)

	for _, client := range clients {
		height := client.LatestHeight()
		if height.Cmp(bestHeight) > 0 {
			// 块高更高，重置最佳列表
			bestHeight = height
			bests = []Client{client}
		} else if height.Cmp(bestHeight) == 0 {
			// 块高相同，添加到最佳列表
			bests = append(bests, client)
		}
	}

	if len(bests) == 0 {
		// 没有找到有效的客户端
		c.logger.Warn("no healthy Client in cluster", nil)
		return
	}

	c.mu.Lock()
	c.bests = bests
	c.mu.Unlock()
}

// RecomputeBest 选择具有最高块高的客户端
func (c *Cluster) RecomputeBest() {
	c.recomputeBest()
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
