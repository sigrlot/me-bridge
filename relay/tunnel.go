package relay

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
)

// TunnelHealth 通道健康状态
type TunnelHealth struct {
	Name            string
	SourceChainID   *big.Int
	TargetChainID   *big.Int
	CurrentHeight   *big.Int
	ProcessedNonce  *big.Int
	PendingMessages int
	LastProcessedAt time.Time
	IsHealthy       bool
	Error           error
}

// tunnel 单向通道接口
type tunnel interface {
	// Start 启动通道
	Start(ctx context.Context, fromHeight *big.Int) error

	// Stop 停止通道
	Stop() error

	// Health 返回健康状态
	Health() (*TunnelHealth, error)

	// Name 返回通道名称
	Name() string
}

// Tunnel 默认通道实现
type Tunnel struct {
	name string

	// 源链监听器
	listener Listener

	// 目标链执行器
	executor Executor

	// 消息队列
	queue *Queue

	// 状态管理
	state    *State
	stateMgr StateManager

	// 生命周期
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	logger *log.Logger
}

// NewTunnel 创建新的单向通道
func NewTunnel(
	name string,
	listener Listener,
	executor Executor,
	stateMgr StateManager,
) *Tunnel {
	return &Tunnel{
		name:     name,
		listener: listener,
		executor: executor,
		stateMgr: stateMgr,
		logger:   log.WithComponent("tunnel-" + name),
	}
}

// Start 启动通道
func (t *Tunnel) Start(ctx context.Context, fromHeight *big.Int) error {
	// 创建可取消的上下文
	t.ctx, t.cancel = context.WithCancel(ctx)

	// 加载状态
	state, err := t.stateMgr.Load()
	if err != nil {
		return fmt.Errorf("failed to load state: %w", err)
	}

	// 如果提供了起始高度且大于保存的高度，使用提供的高度
	if fromHeight != nil && fromHeight.Cmp(state.Height) > 0 {
		state.Height = fromHeight
	}
	t.state = state

	// 初始化消息队列
	t.queue = NewQueue(state.EventNonce, 1024)

	// 启动执行器（初始化 nonce 等）
	if err := t.executor.Start(t.ctx); err != nil {
		return fmt.Errorf("failed to start executor: %w", err)
	}

	// 启动监听器
	if err := t.listener.Start(t.ctx, state.Height, t.queue.InChan()); err != nil {
		t.executor.Stop()
		return fmt.Errorf("failed to start listener: %w", err)
	}

	// 启动消息处理循环
	t.wg.Add(1)
	go t.processLoop()

	t.logger.Info("Tunnel started", map[string]any{
		"name":       t.name,
		"fromHeight": state.Height.String(),
		"eventNonce": state.EventNonce.String(),
	})

	return nil
}

// processLoop 消息处理循环
func (t *Tunnel) processLoop() {
	defer t.wg.Done()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case msg, ok := <-t.queue.OutChan():
			if !ok {
				t.logger.Info("Queue closed, stopping process loop")
				return
			}

			// 执行消息
			if err := t.executor.Execute(t.ctx, msg); err != nil {
				t.logger.Error("Failed to execute message", map[string]any{
					"message": msg,
					"error":   err,
				})
				// TODO: 错误处理策略（重试、跳过等）
				continue
			}

			// 更新状态
			t.state.EventNonce = msg.GetNonce()
			t.logger.Debug("Message executed", map[string]any{
				"nonce": msg.GetNonce().String(),
			})

		case <-ticker.C:
			// 定期保存状态
			if err := t.stateMgr.Save(t.state); err != nil {
				t.logger.Error("Failed to save state", map[string]any{"error": err})
			}

		case <-t.ctx.Done():
			t.logger.Info("Process loop stopped by context")
			// 最后保存一次状态
			if t.state != nil {
				t.stateMgr.Save(t.state)
			}
			return
		}
	}
}

// Stop 停止通道
func (t *Tunnel) Stop() error {
	if t.cancel != nil {
		t.cancel()
	}
	t.wg.Wait()

	// 停止监听器和执行器
	if err := t.listener.Stop(); err != nil {
		t.logger.Error("Failed to stop listener", map[string]any{"error": err})
	}

	if err := t.executor.Stop(); err != nil {
		t.logger.Error("Failed to stop executor", map[string]any{"error": err})
	}

	// 最后保存状态
	if t.state != nil {
		if err := t.stateMgr.Save(t.state); err != nil {
			t.logger.Error("Failed to save final state", map[string]any{"error": err})
		}
	}

	t.logger.Info("Tunnel stopped", map[string]any{"name": t.name})
	return nil
}

// Health 返回通道健康状态
func (t *Tunnel) Health() (*TunnelHealth, error) {
	listenerHealth, err := t.listener.Health()
	if err != nil {
		return nil, fmt.Errorf("failed to get listener health: %w", err)
	}

	executorHealth, err := t.executor.Health()
	if err != nil {
		return nil, fmt.Errorf("failed to get executor health: %w", err)
	}

	return &TunnelHealth{
		Name:            t.name,
		SourceChainID:   listenerHealth.ChainID,
		TargetChainID:   executorHealth.ChainID,
		CurrentHeight:   t.state.Height,
		ProcessedNonce:  t.state.EventNonce,
		PendingMessages: 0, // TODO: 实现 Queue.Len() 方法
		IsHealthy:       listenerHealth.IsHealthy && executorHealth.IsHealthy,
	}, nil
}

// Name 返回通道名称
func (t *Tunnel) Name() string {
	return t.name
}
