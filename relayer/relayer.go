package relayer

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
)

// RelayerManager 管理跨链状态
type RelayerManager interface {
	// GetStartPoints 获取当前链上已确认的跨链区块状态
	GetStartPoints() (height uint64, externalHeight uint64, err error)
}

// Relayer 跨链中继器
type Relayer struct {
	name string

	// 区块链端点
	source Endpoint
	target Endpoint

	// 消息队列
	sourceQueue chan Message
	targetQueue chan Message

	// 状态管理
	state    *RelayStatus
	stateMgr StateManager

	// 错误通道
	errCh chan error

	// 生命周期
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	logger *log.Logger
}

// RelayStatus 中继器状态
type RelayStatus struct {
	Name        string         // 中继器名称
	Source      EndpointStatus // 源链健康状态
	Target      EndpointStatus // 目标链健康状态
	IsRunning   bool           // 整体是否健康
	LastChecked string         // 最后检查时间
}

// NewRelay 创建新的中继器
func NewRelay(name string, source, target Endpoint) *Relayer {
	return &Relayer{
		name:   name,
		source: source,
		target: target,
		errCh:  make(chan error, 10),
		logger: log.WithComponent("relay-" + name),
	}
}

// Name 返回中继器名称
func (r *Relayer) Name() string {
	return r.name
}

// Start 启动中继器
func (r *Relayer) Start(ctx context.Context) error {
	r.ctx, r.cancel = context.WithCancel(ctx)

	// 初始化状态管理器
	r.stateMgr = NewFileStateManager(r.name)

	// 获取可用的监听器和执行器
	if err := r.source.Refresh(); err != nil {
		return fmt.Errorf("failed to refresh source endpoint: %w", err)
	}
	if err := r.target.Refresh(); err != nil {
		return fmt.Errorf("failed to refresh target endpoint: %w", err)
	}

	// 获取启动块高
	targetHeight, sourceHeight, err := r.startPoints()
	if err != nil {
		return fmt.Errorf("failed to get observed height from target executor: %w", err)
	}

	// 初始化源端点
	if err := r.startSource(sourceHeight); err != nil {
		return fmt.Errorf("failed to init source endpoint: %w", err)
	}
	// 初始化目标端点
	if err := r.startTarget(targetHeight); err != nil {
		return fmt.Errorf("failed to init target endpoint: %w", err)
	}

	// 启动监听和处理
	r.wg.Add(2)
	go r.processSourceLoop()
	go r.processTargetLoop()

	// 启动定期批次构建
	r.wg.Add(1)
	go r.buildBatchLoop()

	// 启动状态持久化
	r.wg.Add(1)
	go r.stateLoop()

	// 启动错误监控
	r.wg.Add(1)
	go r.errorLoop()

	// 启动健康检查
	r.wg.Add(1)
	go r.stateCheck()

	r.logger.Info("Relay started", map[string]any{
		"name":             r.name,
		"sourceHeight":     r.state.Source.Listener.Height.Load(),
		"sourceEventNonce": r.state.Source.Listener.EventNonce.Load(),
		"targetHeight":     r.state.Target.Listener.Height.Load(),
		"targetEventNonce": r.state.Target.Listener.EventNonce.Load(),
	})

	return nil
}

func (r *Relayer) startPoints() (uint64, uint64, error) {
	mrg, ok := r.target.Executor().(RelayerManager)
	if !ok {
		return 0, 0, fmt.Errorf("target endpoint does not implement StartManager")
	}

	return mrg.GetStartPoints()
}

// startSource 启动源端点
func (r *Relayer) startSource(height uint64) error {
	// 获取可用的监听器和执行器
	listener := r.source.Listener()
	executor := r.source.Executor()

	// 初始化监听器
	if err := listener.Init(r.errCh); err != nil {
		return fmt.Errorf("failed to init source listener: %w", err)
	}
	if err := listener.Subscribe(r.ctx, height, r.sourceQueue); err != nil {
		return fmt.Errorf("failed to subscribe source listener: %w", err)
	}

	// 初始化执行器
	if err := executor.Init(r.errCh); err != nil {
		return fmt.Errorf("failed to init source executor: %w", err)
	}

	r.logger.Info("Source chain initialized", map[string]any{
		"fromHeight": height,
	})

	return nil
}

// startTarget 启动目标端点
func (r *Relayer) startTarget(height uint64) error {
	// 获取可用的监听器和执行器
	listener := r.target.Listener()
	executor := r.target.Executor()

	// 初始化监听器
	if err := listener.Init(r.errCh); err != nil {
		return fmt.Errorf("failed to start target listener: %w", err)
	}
	if err := listener.Subscribe(r.ctx, height, r.targetQueue); err != nil {
		return fmt.Errorf("failed to subscribe target listener: %w", err)
	}

	// 初始化执行器
	if err := executor.Init(r.errCh); err != nil {
		return fmt.Errorf("failed to start target executor: %w", err)
	}

	r.logger.Info("Target chain initialized", map[string]any{
		"fromHeight": height,
	})

	return nil
}

// processSourceLoop 处理源链消息（消息路由）
func (r *Relayer) processSourceLoop() {
	defer r.wg.Done()

	for {
		select {
		case msg, ok := <-r.sourceQueue:
			if !ok {
				r.logger.Info("Source queue closed")
				return
			}
			nonceType, nonce := msg.GetNonce()

			// 根据消息类型路由到不同的执行器
			if err := r.processSourceMsg(msg); err != nil {

				r.logger.Error("Failed to route source message", map[string]any{
					"nonceType": nonceType,
					"nonce":     nonce,
					"error":     err,
				})
				r.errCh <- fmt.Errorf("source message routing error: %w", err)
				continue
			}

			// 更新源链状态
			r.state.Source.Listener.EventNonce.Store(nonce)
			r.logger.Debug("Source message processed", map[string]any{
				"nonce": nonce,
			})

		case <-r.ctx.Done():
			r.logger.Info("Source message processor stopped")
			return
		}
	}
}

// processSourceMsg 源链消息到对应的执行器
func (r *Relayer) processSourceMsg(msg Message) error {
	switch m := msg.(type) {
	case AddBridgeTokenMsg:
		// 添加跨链代币消息：源链 → 目标链
		r.logger.Info("Routing AddBridgeTokenMsg to target executor", map[string]any{
			"eventNonce": m.EventNonce,
			"token":      m.TokenContract,
			"name":       m.Name,
			"symbol":     m.Symbol,
			"decimals":   m.Decimals,
		})
		executor := r.target.Executor()
		return executor.Execute(r.ctx, msg)

	case SendToMeMsg:
		// 跨入消息：源链 → 目标链
		r.logger.Info("Routing SendIn message to target executor", map[string]any{
			"token":    m.TokenContract,
			"sender":   m.Sender,
			"receiver": m.Receiver,
			"amount":   m.Amount,
			"nonce":    m.EventNonce,
		})
		executor := r.target.Executor()
		return executor.Execute(r.ctx, msg)

	default:
		return fmt.Errorf("unknown message type from source chain: %T", msg)
	}
}

// processTargetLoop 处理目标链消息（消息路由）
func (r *Relayer) processTargetLoop() {
	defer r.wg.Done()

	for {
		select {
		case msg, ok := <-r.targetQueue:
			if !ok {
				r.logger.Info("Target queue closed")
				return
			}
			nonceType, nonce := msg.GetNonce()

			// 根据消息类型路由到不同的执行器
			if err := r.processTargetMsg(msg); err != nil {
				r.logger.Error("Failed to route target message", map[string]any{
					"nonceType": nonceType,
					"nonce":     nonce,
					"error":     err,
				})
				r.errCh <- fmt.Errorf("target message routing error: %w", err)
				continue
			}

			// 更新目标链状态
			r.state.Target.Listener.EventNonce.Store(nonce)
			r.logger.Debug("Target message processed", map[string]any{
				"nonce": nonce,
			})

		case <-r.ctx.Done():
			r.logger.Info("Target message processor stopped")
			return
		}
	}
}

// processTargetMsg 路由目标链消息到对应的执行器
func (r *Relayer) processTargetMsg(msg Message) error {
	switch m := msg.(type) {
	case RelaySetConfirmMsg:
		// RelaySet 确认消息：目标链 → 目标链
		r.logger.Info("Routing RelaySetConfirmMsg to target executor", map[string]any{
			"network":      m.Network,
			"relayerNonce": m.RelayerNonce,
		})
		executor := r.target.Executor()
		return executor.Execute(r.ctx, msg)

	case RelaySetUpdateMsg:
		// RelaySet 更新消息：目标链 → 源链
		r.logger.Info("Routing RelaySetUpdateMsg to source executor", map[string]any{
			"network": m.RawEvent.Network,
			// "relayerNonce": m.RawEvent.RelayerNonce,
		})
		executor := r.source.Executor()
		return executor.Execute(r.ctx, msg)

	case OutgoingBatchConfirmMsg:
		// 批量跨出确认消息：目标链 → 目标链
		r.logger.Info("Routing batch confirm message to target executor", map[string]any{
			"token":        m.TokenContract,
			"batchNonce":   m.BatchNonce,
			"relayerNonce": m.RelayNonce,
			"batchTimeout": m.BatchTimeout,
		})
		executor := r.target.Executor()
		return executor.Execute(r.ctx, msg)

	case OutgoingBatchMsg:
		// 批量跨出消息：目标链 → 源链
		r.logger.Info("Routing batch message to source executor", map[string]any{
			"token":        m.RawEvent.TokenContract,
			"batchNonce":   m.RawEvent.BatchNonce,
			"relayerNonce": m.CompositeNonce[0],
			"batchTimeout": m.BatchTimeout,
		})
		executor := r.source.Executor()
		return executor.Execute(r.ctx, msg)

	default:
		return fmt.Errorf("unknown message type from target chain: %T", msg)
	}
}

// buildBatchLoop 定期构建批次消息
func (r *Relayer) buildBatchLoop() {
	defer r.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			// 构建目标链批次
			msg := &CreateBatchMsg{
				Network:       r.source.Name(),
				TokenContract: "",
			}

			if err := r.target.Executor().Execute(r.ctx, msg); err != nil {
				r.logger.Error("Failed to build batch in target", map[string]any{"error": err})
				// TODO: 构建失败处理（已有待处理batch、缺少交易等）
				r.errCh <- fmt.Errorf("build batch error: %w", err)
			}

		case <-r.ctx.Done():
			r.logger.Info("Batch builder stopped")
		}
	}
}

// persistState 定期持久化状态
func (r *Relayer) stateLoop() {
	defer r.wg.Done()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := r.stateMgr.Save(r.state); err != nil {
				r.logger.Error("Failed to save source state", map[string]any{"error": err})
			}

		case <-r.ctx.Done():
			// 最后保存一次状态
			r.stateMgr.Save(r.state)
			r.logger.Info("State loop stopped")
			return
		}
	}
}

// errorLoop 监控错误并处理
func (r *Relayer) errorLoop() {
	defer r.wg.Done()

	for {
		select {
		case err, ok := <-r.errCh:
			if !ok {
				r.logger.Info("Error channel closed")
				return
			}

			r.logger.Error("Relay error", map[string]any{"error": err})

			r.Stop()
			r.Start(r.ctx)

		case <-r.ctx.Done():
			r.logger.Info("Error monitor stopped")
			return
		}
	}
}

// Stop 停止中继器
func (r *Relayer) Stop() error {
	if r.cancel != nil {
		r.cancel()
	}

	// 关闭错误通道
	close(r.errCh)

	// 等待所有协程退出
	r.wg.Wait()

	// 最后保存状态
	if r.state != nil && r.stateMgr != nil {
		r.stateMgr.Save(r.state)
	}

	r.logger.Info("Relay stopped", map[string]any{"name": r.name})
	return nil
}

// Status 返回中继器状态
func (r *Relayer) Status() (RelayStatus, error) {
	sourceStatus := r.source.Status()
	targetStatus := r.target.Status()

	// 整体健康状态
	isHealthy := sourceStatus.IsRunning && targetStatus.IsRunning

	return RelayStatus{
		Name:        r.name,
		Source:      sourceStatus,
		Target:      targetStatus,
		IsRunning:   isHealthy,
		LastChecked: time.Now().Format(time.RFC3339),
	}, nil
}

// stateCheck 定期进行健康检查
func (r *Relayer) stateCheck() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
			// 获取健康状态
			state, err := r.Status()
			if err != nil {
				r.logger.Error("State check failed", map[string]any{
					"error": err.Error(),
				})
				continue
			}

			r.logger.Info("State check", map[string]any{
				"sourceHealthy": state.Source.IsRunning,
				"targetHealthy": state.Target.IsRunning,
				"isHealthy":     state.IsRunning,
				"lastChecked":   state.LastChecked,
			})
		}
	}
}
