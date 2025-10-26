package infra

import (
	"context"
	"math/big"
	"math/rand"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/types"
)

type Node interface {
	// Name 节点名称
	Name() string

	// LatestHeight 获取最新高度
	LatestHeight() (*big.Int, error)
}

type cluster interface {
	RandomBest() Node
}

// Cluster 管理一组区块链节点，并提供最佳的当前节点
type Cluster struct {
	mu    sync.RWMutex
	bests []Node

	nodes           []Node
	monitorInterval time.Duration
	stopCh          chan struct{}

	errorHandler types.ErrorHandler
	logger       *log.Logger
}

// NewCluster 使用给定的节点和监控间隔创建新的集群
func NewCluster(nodes []Node, monitorInterval time.Duration) *Cluster {
	c := &Cluster{
		nodes:           nodes,
		monitorInterval: monitorInterval,
		stopCh:          make(chan struct{}),
		logger:          log.WithComponent("cluster"),
		errorHandler:    nil,
	}
	c.RecomputeBest()
	return c
}

// RandomBest 返回随机最佳节点
func (c *Cluster) RandomBest() Node {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.bests) == 0 {
		return nil
	}

	idx := rand.Intn(len(c.bests))
	return c.bests[idx]
}

// Nodes 返回当前节点列表的副本
func (c *Cluster) Nodes() []Node {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Node, len(c.nodes))
	copy(out, c.nodes)
	return out
}

// SetNodes 替换节点集合并重新计算最佳当前节点
func (c *Cluster) SetNodes(Nodes []Node) {
	c.mu.Lock()
	c.nodes = append([]Node(nil), Nodes...)
	c.mu.Unlock()
	c.RecomputeBest()
}

// Start 开启后台监控并自动选择最新的节点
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

// monitorLoop 定期重新计算最佳节点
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

// recomputeBest 选择具有最高块高的节点
func (c *Cluster) recomputeBest() {
	c.mu.RLock()
	Nodes := append([]Node(nil), c.nodes...)
	c.mu.RUnlock()

	if len(Nodes) == 0 {
		return
	}

	var (
		bests      []Node
		bestHeight = big.NewInt(0)
	)

	for _, client := range Nodes {
		height, err := client.LatestHeight()
		if err != nil {
			c.logger.Warn("failed to get latest height from client", map[string]any{
				"error":  err.Error(),
				"client": client.Name(),
			})
			continue
		}
		if height.Cmp(bestHeight) > 0 {
			// 块高更高，重置最佳列表
			bestHeight = height
			bests = []Node{client}
		} else if height.Cmp(bestHeight) == 0 {
			// 块高相同，添加到最佳列表
			bests = append(bests, client)
		}
	}

	if len(bests) == 0 {
		// 没有找到有效的节点
		c.logger.Warn("no healthy Client in cluster", nil)
		return
	}

	c.mu.Lock()
	c.bests = bests
	c.mu.Unlock()
}

// RecomputeBest 选择具有最高块高的节点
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
