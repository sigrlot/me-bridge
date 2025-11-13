package relayer

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/errors"
	"github.com/st-chain/me-bridge/log"
)

// Relayer 跨链中继器
type Relayer struct {
	name       string
	stateStore StateStore
	errCh      chan error
	logger     *log.Logger

	// 区块链端点
	source      Endpoint
	sourceQueue chan Message
	target      Endpoint
	targetQueue chan Message

	// 生命周期
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// RelayStatus 中继器状态
type RelayStatus struct {
	Name        string         // 中继器名称
	Source      EndpointStatus // 源链健康状态
	Target      EndpointStatus // 目标链健康状态
	IsRunning   bool           // 整体是否健康
	LastChecked string         // 最后检查时间
}

// NewRelayer 创建新的中继器
func NewRelayer(name string, source, target Endpoint) *Relayer {
	return &Relayer{
		name:   name,
		source: source,
		target: target,
		logger: log.WithComponent("relayer"),
	}
}

// Name 返回中继器名称
func (r *Relayer) Name() string {
	return r.name
}

// Start 启动中继器
func (r *Relayer) Start(ctx context.Context) error {
	r.logger.Info("Starting relayer")

	r.ctx, r.cancel = context.WithCancel(ctx)
	r.sourceQueue = make(chan Message, 1024)
	r.targetQueue = make(chan Message, 1024)
	r.errCh = make(chan error, 128)

	// 初始化状态管理器
	r.stateStore = NewFileStateStore(r.name)

	// 启动并更新源端点
	if err := r.source.Start(); err != nil {
		return fmt.Errorf("failed to start source endpoint: %w", err)
	}
	if err := r.source.Refresh(r.errCh); err != nil {
		return fmt.Errorf("failed to refresh source endpoint: %w", err)
	}

	// 启动并更新目标端点
	if err := r.target.Start(); err != nil {
		return fmt.Errorf("failed to start target endpoint: %w", err)
	}
	if err := r.target.Refresh(r.errCh); err != nil {
		return fmt.Errorf("failed to refresh target endpoint: %w", err)
	}

	// 获取跨链桥启动块高
	targetHeight, sourceHeight, err := r.startPoints()
	if err != nil {
		return fmt.Errorf("failed to get observed height from target executor: %w", err)
	}

	// 创建源端点订阅
	// if err := r.source.Listener().Subscribe(sourceHeight, r.sourceQueue); err != nil {
	// 	return fmt.Errorf("failed to subscribe source listener: %w", err)
	// }

	// 创建目标端点订阅
	// if err := r.target.Listener().Subscribe(targetHeight, r.targetQueue); err != nil {
	// 	return fmt.Errorf("failed to subscribe target listener: %w", err)
	// }

	// 启动监听和处理
	r.wg.Add(1)
	// go r.processSourceLoop()
	go r.processTargetLoop()

	// 启动定期批次构建
	r.wg.Add(1)
	go r.buildBatchLoop()

	// 启动状态持久化
	// r.wg.Add(1)
	// go r.stateLoop()

	// 启动错误监控
	r.wg.Add(1)
	go r.errorLoop()

	// 启动健康检查
	// r.wg.Add(1)
	// go r.stateCheck()

	r.logger.Info("Relay started", map[string]any{
		"name":         r.name,
		"sourceHeight": sourceHeight,
		"targetHeight": targetHeight,
	})

	return nil
}

// Restart 重启中继器
func (r *Relayer) Restart(ctx context.Context) error {
	if err := r.Stop(); err != nil {
		return fmt.Errorf("failed to stop relayer: %w", err)
	}
	return r.Start(ctx)
}

// Stop 停止中继器
func (r *Relayer) Stop() error {
	r.logger.Info("Stopping relayer", map[string]any{"name": r.name})

	if r.cancel != nil {
		r.cancel()
	}
	r.wg.Wait()

	// 停止源端点
	if err := r.source.Stop(); err != nil {
		r.logger.Error("Failed to stop source endpoint", map[string]any{"error": err.Error()})
	}

	// 停止目标端点
	if err := r.target.Stop(); err != nil {
		r.logger.Error("Failed to stop target endpoint", map[string]any{"error": err.Error()})
	}

	// 关闭错误通道
	close(r.sourceQueue)
	close(r.targetQueue)
	close(r.errCh)

	// 最后保存状态
	state, err := r.Status()
	if err != nil {
		r.logger.Error("Failed to get relay status for final state persistence", map[string]any{"error": err.Error()})
	} else {
		if err := r.stateStore.Save(&state); err != nil {
			r.logger.Error("Failed to save final relay state", map[string]any{"error": err.Error()})
		}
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

func (r *Relayer) startPoints() (uint64, uint64, error) {
	ok, mrg := r.target.GetStateManager()
	if !ok {
		return 0, 0, fmt.Errorf("target endpoint does not implement StartManager")
	}

	targetHeight, sourceHeight, err := mrg.GetStartPoints()
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get start points: %w", err)
	}

	sourceHeight = max(sourceHeight, r.source.Config().InitHeight)
	targetHeight = max(targetHeight, r.target.Config().InitHeight)

	return targetHeight, sourceHeight, nil
}

// processSourceLoop 处理源链消息（消息路由）
func (r *Relayer) processSourceLoop() {
	r.logger.Info("Starting source message processor")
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
					"msgType":   fmt.Sprintf("%T", msg),
					"nonceType": nonceType,
					"nonce":     nonce,
					"error":     err.Error(),
				})
				r.errCh <- fmt.Errorf("source message routing error: %w", err)
				continue
			}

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
	msgType := fmt.Sprintf("%T", msg)
	nonceType, nonce := msg.GetNonce()

	switch msg.(type) {
	// 特殊消息消息类型路由规则
	default:
		// 默认路由到目标端点
		r.logger.Info("Routing message to target executor", map[string]any{
			"msgType":   msgType,
			"nonceType": nonceType,
			"nonce":     nonce,
		})
		executor := r.target.Executor()
		return executor.Execute(msg)
	}
}

// processTargetLoop 处理目标链消息（消息路由）
func (r *Relayer) processTargetLoop() {
	r.logger.Info("Starting target message processor")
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
					"msgType":   fmt.Sprintf("%T", msg),
					"nonceType": nonceType,
					"nonce":     nonce,
					"error":     err.Error(),
				})
				r.errCh <- fmt.Errorf("target message routing error: %w", err)
				continue
			}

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
	msgType := fmt.Sprintf("%T", msg)
	nonceType, nonce := msg.GetNonce()

	switch msg.(type) {
	case *RelaySetConfirmMsg, *BatchConfirmMsg:
		// RelaySet 确认消息：目标链 → 目标链
		r.logger.Info("Routing message to target executor", map[string]any{
			"msgType":   msgType,
			"nonceType": nonceType,
			"nonce":     nonce,
		})
		executor := r.target.Executor()
		return executor.Execute(msg)

	default:
		// 批量跨出消息：目标链 → 源链
		r.logger.Info("Routing message to source executor", map[string]any{
			"msgType":   msgType,
			"nonceType": nonceType,
			"nonce":     nonce,
		})
		executor := r.source.Executor()
		return executor.Execute(msg)
	}
}

// buildBatchLoop 定期构建批次消息
func (r *Relayer) buildBatchLoop() {
	r.logger.Info("Starting batch build looper")
	defer r.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			// 构建目标链批次
			// TODO: 打包不同的Token
			msg := &CreateBatchMsg{
				Network: r.source.Config().Network,
				Token:   "usdt",
			}

			if err := r.target.Executor().Execute(msg); err != nil {
				r.logger.Error("Failed to build batch in target", map[string]any{"error": err.Error()})
				r.errCh <- fmt.Errorf("build batch error: %w", err)
			}

		case <-r.ctx.Done():
			r.logger.Info("Batch build looper stopped")
			return
		}
	}
}

// persistState 定期持久化状态
func (r *Relayer) stateLoop() {
	r.logger.Info("Starting state store looper")
	defer r.wg.Done()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			state, err := r.Status()
			if err != nil {
				r.logger.Error("Failed to get relay status for state store", map[string]any{"error": err.Error()})
				continue
			}

			if err := r.stateStore.Save(&state); err != nil {
				r.logger.Error("Failed to save source state", map[string]any{"error": err.Error()})
			}

		case <-r.ctx.Done():
			// 最后保存一次状态
			state, err := r.Status()
			if err != nil {
				r.logger.Error("Failed to get relay status for state store", map[string]any{"error": err.Error()})
			} else {
				if err := r.stateStore.Save(&state); err != nil {
					r.logger.Error("Failed to save source state", map[string]any{"error": err.Error()})
				}
			}

			r.logger.Info("State store looper stopped")
			return
		}
	}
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

// errorLoop 监控错误并处理
func (r *Relayer) errorLoop() {
	r.logger.Info("Starting error monitor")
	defer r.wg.Done()

	for {
		select {
		case err, ok := <-r.errCh:
			if !ok {
				r.logger.Info("Error channel closed")
				return
			}

			r.logger.Error("Relay error", map[string]any{"error": err.Error()})

			// TODO: 将错误恢复处理移出relayer
			// r.Stop()
			// r.Start(r.ctx)

		case <-r.ctx.Done():
			r.logger.Info("Error monitor stopped")
			return
		}
	}
}

// HandleError 处理中继器业务级别的错误
func (r *Relayer) HandleError(ctx context.Context, err error, metadata map[string]interface{}) error {
	r.logger.Debug("relayer handling error", map[string]any{
		"error":    err.Error(),
		"metadata": fmt.Sprintf("%v", metadata),
	})

	// 交易错误
	if strings.Contains(err.Error(), errors.ErrBatchNotProfitable) {
		r.logger.Warn("Ignoring error: new batch would not be more profitable")
		return nil
	}

	return err
}
