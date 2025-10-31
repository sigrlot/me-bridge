package infra

import (
	"context"
	"fmt"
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
	LatestHeight() uint64

	// Init 初始化节点
	Init() error

	// Close 关闭节点
	Close() error
}

type cluster interface {
	RandomBest() Node
}

// Cluster 管理一组区块链节点，并提供最佳的当前节点
type Cluster struct {
	currentBest Node // TODO: 自动替换节点，实现服务级的自动节点路由
	bests       []Node
	nodes       []Node
	mu          sync.RWMutex
	errCh       chan error
	logger      *log.Logger

	monitorInterval time.Duration
	maxHeightLag    uint64 // 允许的最大块高落后数

	ctx    context.Context
	cancel context.CancelFunc
}

// NewCluster 使用给定的节点和监控间隔创建新的集群
func NewCluster(nodes []Node, monitorInterval time.Duration, maxHeightLag uint64, errCh chan error) *Cluster {
	c := &Cluster{
		nodes:           nodes,
		monitorInterval: monitorInterval,
		maxHeightLag:    maxHeightLag,
		errCh:           errCh,
		logger:          log.WithComponent("cluster"),
	}
	// c.RecomputeBest()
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
	c.recomputeBest()
}

// Start 开启后台监控并自动选择最新的节点
func (c *Cluster) Start(ctx context.Context) error {
	c.ctx, c.cancel = context.WithCancel(ctx)

	if c.monitorInterval <= 0 {
		c.logger.Fatal("invalid monitor interval", map[string]any{"interval": c.monitorInterval})
	}

	go c.monitorLoop()

	return nil
}

// Stop 停止后台监控
func (c *Cluster) Stop() error {
	if c.cancel != nil {
		c.cancel()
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
		case <-c.ctx.Done():
			c.logger.Info("cluster monitor loop stopped", map[string]any{
				"reason": c.ctx.Err(),
			})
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
		bestHeight uint64
	)

	for _, client := range Nodes {
		height := client.LatestHeight()
		if height == 0 {
			c.logger.Warn("failed to get latest height from client", map[string]any{
				"client": client.Name(),
				"height": height,
			})
			continue
		}

		if height > bestHeight {
			// 块高更高，重置最佳列表
			bestHeight = height
			bests = []Node{client}
		} else if height == bestHeight {
			// 块高相同，添加到最佳列表
			bests = append(bests, client)
		}
	}

	if len(bests) == 0 {
		// 没有找到有效的节点
		c.logger.Warn("no healthy Client in cluster", nil)
		return
	}

	// 检查当前最佳节点是否落后
	c.checkHeightLag(bestHeight)

	c.mu.Lock()
	c.bests = bests
	c.mu.Unlock()
}

// checkHeightLag 检查当前最佳节点是否落后于集群中的最高块高
func (c *Cluster) checkHeightLag(bestHeight uint64) {
	if c.currentBest.LatestHeight()+c.maxHeightLag < bestHeight {
		c.logger.Warn("current node is lagging behind", map[string]any{
			"node":          c.currentBest.Name(),
			"currentHeight": c.currentBest.LatestHeight(),
			"bestHeight":    bestHeight,
			"lag":           bestHeight - c.currentBest.LatestHeight(),
			"maxLag":        c.maxHeightLag,
		})

		// 发送错误信号
		select {
		case c.errCh <- fmt.Errorf("%w: node=%s, currentHeight=%d, bestHeight=%d, lag=%d",
			types.ErrNodeLagging, c.currentBest.Name(), c.currentBest.LatestHeight(), bestHeight, bestHeight-c.currentBest.LatestHeight()):
		default:
			c.logger.Error("error channel is full, skipping lag notification", map[string]any{
				"node":          c.currentBest.Name(),
				"currentHeight": c.currentBest.LatestHeight(),
				"bestHeight":    bestHeight,
				"lag":           bestHeight - c.currentBest.LatestHeight(),
				"maxLag":        c.maxHeightLag,
			})
		}
	}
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
