package infra

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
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

type Cluster interface {
	// Nodes 获取当前节点列表
	Nodes() []Node

	// SetNodes 设置节点列表
	SetNodes(nodes []Node)

	// CurrentBest 返回当前最佳节点
	CurrentBest() Node

	// RandomBest 返回随机最佳节点
	RandomBest() Node

	// Start 启动集群监控
	Start() error

	// Stop 停止集群监控
	Stop() error
}

// BaseCluster 管理一组区块链节点，并提供最佳的当前节点
type BaseCluster struct {
	network     string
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

// NewBaseCluster 使用给定的节点和监控间隔创建新的集群
func NewBaseCluster(network string, nodes []Node, monitorInterval time.Duration, maxHeightLag uint64, errCh chan error) *BaseCluster {
	if monitorInterval <= 0 {
		monitorInterval = 30 * time.Second // 默认监控间隔 30 秒
	}
	if maxHeightLag == 0 {
		maxHeightLag = 20 // 默认允许最大落后 20 个块高
	}

	c := &BaseCluster{
		network:         network,
		nodes:           nodes,
		monitorInterval: monitorInterval,
		maxHeightLag:    maxHeightLag,
		errCh:           errCh,
		logger:          log.WithComponent(fmt.Sprintf("%s-cluster", network)),
	}

	return c
}

// Start 开启后台监控并自动选择最新的节点
func (c *BaseCluster) Start() error {
	c.logger.Debug("Cluster starting")
	c.ctx, c.cancel = context.WithCancel(context.Background())

	if c.monitorInterval <= 0 {
		c.logger.Fatal("invalid monitor interval", map[string]any{"interval": c.monitorInterval})
	}

	// 初始化所有节点
	// TODO: 并行初始化
	for _, node := range c.nodes {
		if err := node.Init(); err != nil {
			c.logger.Error("failed to initialize node", map[string]any{
				"node":  node.Name(),
				"error": err.Error(),
			})
			return fmt.Errorf("failed to initialize node %s: %w", node.Name(), err)
		}
	}

	// 初始计算最佳节点
	if err := c.recomputeBest(); err != nil {
		return fmt.Errorf("failed to recompute best node: %w", err)
	}

	// 启动监控循环
	go c.monitorLoop()

	c.logger.Info("Cluster started")
	return nil
}

// Stop 停止后台监控
func (c *BaseCluster) Stop() error {
	c.logger.Debug("Cluster stopping")

	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.cancel != nil {
		c.cancel()
	}

	// 关闭所有节点
	// TODO: 并行关闭
	for _, node := range c.nodes {
		if err := node.Close(); err != nil {
			c.logger.Error("failed to close node", map[string]any{
				"node":  node.Name(),
				"error": err.Error(),
			})
			return fmt.Errorf("failed to close node %s: %w", node.Name(), err)
		}
	}

	c.logger.Debug("Cluster stopped")
	return nil
}

// CurrentBest 返回当前最佳节点
func (c *BaseCluster) CurrentBest() Node {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.currentBest
}

// RandomBest 返回随机最佳节点
func (c *BaseCluster) RandomBest() Node {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.bests) == 0 {
		return nil
	}

	idx := rand.Intn(len(c.bests))
	c.currentBest = c.bests[idx]
	c.logger.Debug("RandomBest selected node", map[string]any{
		"node": c.currentBest.Name(),
	})
	return c.currentBest
}

// Nodes 返回当前节点列表的副本
func (c *BaseCluster) Nodes() []Node {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Node, len(c.nodes))
	copy(out, c.nodes)
	return out
}

// SetNodes 替换节点集合并重新计算最佳当前节点
func (c *BaseCluster) SetNodes(Nodes []Node) {
	c.mu.Lock()
	c.nodes = append([]Node(nil), Nodes...)
	c.mu.Unlock()
	c.recomputeBest()
}

// monitorLoop 定期重新计算最佳节点
func (c *BaseCluster) monitorLoop() {
	ticker := time.NewTicker(c.monitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			err := c.recomputeBest()
			if err != nil {
				c.HandleError(c.ctx, err, nil)
			}
		case <-c.ctx.Done():
			c.logger.Debug("cluster monitor loop stopped", map[string]any{
				"reason": c.ctx.Err(),
			})
			return
		}
	}
}

// recomputeBest 选择具有最高块高的节点
func (c *BaseCluster) recomputeBest() error {
	c.mu.RLock()
	Nodes := append([]Node(nil), c.nodes...)
	c.mu.RUnlock()

	if len(Nodes) == 0 {
		c.logger.Error("no nodes in cluster")
		return fmt.Errorf("no nodes in cluster")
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
				"height": fmt.Sprintf("%v", height),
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
		c.logger.Error("no healthy Client in cluster")
		return fmt.Errorf("no healthy Client in cluster")
	}

	// 更新最佳节点列表
	c.mu.Lock()
	c.bests = bests
	c.mu.Unlock()

	// 检查当前最佳节点是否落后
	if c.currentBest != nil {
		if err := c.checkHeightLag(bestHeight); err != nil {
			c.logger.Error("error checking height lag", map[string]any{
				"error": err.Error(),
			})
			return fmt.Errorf("error checking height lag: %w", err)
		}
	}

	return nil
}

// checkHeightLag 检查当前最佳节点是否落后于集群中的最高块高
func (c *BaseCluster) checkHeightLag(bestHeight uint64) error {
	if c.currentBest == nil {
		return fmt.Errorf("current best node is nil")
	}

	if c.currentBest.LatestHeight()+c.maxHeightLag < bestHeight {
		c.logger.Warn("current node is lagging behind cluster", map[string]any{
			"node":          c.currentBest.Name(),
			"currentHeight": c.currentBest.LatestHeight(),
			"bestHeight":    bestHeight,
			"lag":           bestHeight - c.currentBest.LatestHeight(),
			"maxLag":        c.maxHeightLag,
		})

		err := fmt.Errorf("node is lagging behind cluster: node=%s, currentHeight=%d, bestHeight=%d, lag=%d",
			c.currentBest.Name(), c.currentBest.LatestHeight(), bestHeight, bestHeight-c.currentBest.LatestHeight())
		// 发送错误信号
		// TODO: 自动替换请求路由的节点，无需发送错误信号
		select {
		case c.errCh <- err:
		default:
			c.logger.Error("error channel is full, skipping lag notification", map[string]any{
				"node":          c.currentBest.Name(),
				"currentHeight": c.currentBest.LatestHeight(),
				"bestHeight":    bestHeight,
				"lag":           bestHeight - c.currentBest.LatestHeight(),
				"maxLag":        c.maxHeightLag,
			})
		}

		return err
	}

	return nil
}

// HandleError 处理集群级别的错误
func (c *BaseCluster) HandleError(ctx context.Context, err error, metadata map[string]interface{}) {
	c.logger.Debug("cluster handling error", map[string]any{
		"error":    err.Error(),
		"metadata": metadata,
	})

	c.errCh <- err
}
