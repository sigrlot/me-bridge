package relayer

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/log"
)

// Relayer 跨链中继器
type Relayer struct {
	name       string
	stateStore StateStore
	errCh      chan error
	logger     *log.Logger

	// 支持的代币
	tokens []config.TokenConfig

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
func NewRelayer(name string, tokens []config.TokenConfig, source, target Endpoint) *Relayer {
	return &Relayer{
		name:   name,
		tokens: tokens,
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
func (r *Relayer) Start() error {
	r.logger.Info("Relayer starting")

	r.ctx, r.cancel = context.WithCancel(context.Background())
	// r.sourceQueue = make(chan Message, 1024)
	// r.targetQueue = make(chan Message, 1024)
	r.sourceQueue = make(chan Message)
	r.targetQueue = make(chan Message)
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

	// 获取源端启动块高
	sourceHeight, err := r.GetSourceStartHeight()
	if err != nil {
		return fmt.Errorf("failed to get observed height from target executor: %w", err)
	}

	// 创建源端点订阅
	if err := r.source.Listener().Subscribe(sourceHeight, r.sourceQueue); err != nil {
		return fmt.Errorf("failed to subscribe source listener: %w", err)
	}

	// 获取源端当前nonce
	sourceNonce, err := r.GetSourceCurrentNonce()
	if err != nil {
		return fmt.Errorf("failed to get source current nonce: %w", err)
	}

	// 创建目标端点订阅
	if err := r.target.Listener().Subscribe(sourceNonce, r.targetQueue); err != nil {
		return fmt.Errorf("failed to subscribe target listener: %w", err)
	}

	// 启动源端处理器
	r.wg.Add(1)
	go r.processSourceLoop()

	// 启动目标端处理器
	r.wg.Add(1)
	go r.processTargetLoop()

	// 启动定期批次构建
	r.wg.Add(1)
	go r.buildBatchLoop()

	// 启动状态持久化（暂不使用）
	// r.wg.Add(1)
	// go r.stateLoop()

	// 启动错误监控
	r.wg.Add(1)
	go r.errorLoop()

	// 启动健康检查（暂不使用）
	// r.wg.Add(1)
	// go r.stateCheck()

	r.logger.Info("Relay started", map[string]any{
		"name":         r.name,
		"sourceHeight": fmt.Sprintf("%v", sourceHeight),
		"sourceNonce":  fmt.Sprintf("%v", sourceNonce),
	})

	return nil
}

// Restart 重启中继器
func (r *Relayer) Restart() error {
	if err := r.Stop(); err != nil {
		return fmt.Errorf("failed to stop relayer: %w", err)
	}

	time.Sleep(5 * time.Second)
	return r.Start()
}

// Stop 停止中继器
func (r *Relayer) Stop() error {
	r.logger.Info("Relayer Stopping", map[string]any{"name": r.name})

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

// GetSourceCurrentNonce 获取源端当前跨链中继器的 nonce
func (r *Relayer) GetSourceCurrentNonce() (uint64, error) {
	ok, infoPrv := r.source.GetSourceInfoProvide()
	if !ok {
		return 0, fmt.Errorf("source endpoint does not implement SourceInfoProvide")
	}

	nonce, err := infoPrv.GetRelayerNonce()
	if err != nil {
		return 0, fmt.Errorf("failed to get relayer nonce: %w", err)
	}

	return nonce.Uint64(), nil
}

// GetSourceStartHeight 获取源端启动块高
func (r *Relayer) GetSourceStartHeight() (uint64, error) {
	ok, mrg := r.target.GetSourceStateManager()
	if !ok {
		return 0, fmt.Errorf("target endpoint does not implement StartManager")
	}

	sourceHeight, err := mrg.GetStartHeight()
	if err != nil {
		return 0, fmt.Errorf("failed to get start points: %w", err)
	}

	sourceHeight = max(sourceHeight, r.source.Config().InitHeight)

	return sourceHeight, nil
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

			// 根据消息类型路由到不同的执行器，失败重试
			processSourceMsg := func() (any, error) {
				return nil, r.processSourceMsg(msg)
			}
			_, err := common.ConditionRetry(3, 3*time.Second, processSourceMsg, common.IsConnErrs)
			if err != nil {
				r.logger.Error("Failed to route source message", map[string]any{
					"msgType":   fmt.Sprintf("%T", msg),
					"nonceType": nonceType,
					"nonce":     nonce,
					"error":     err.Error(),
				})
				r.errCh <- fmt.Errorf("source message routing error: %w", err)

				// 停止处理源链消息
				r.logger.Info("Source message processor stopped")
				return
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

			// 根据消息类型路由到不同的执行器，失败重试
			processTargetMsg := func() (any, error) {
				return nil, r.processTargetMsg(msg)
			}
			_, err := common.ConditionRetry(3, 3*time.Second, processTargetMsg, common.IsConnErrs)
			if err != nil {
				r.logger.Error("Failed to route target message", map[string]any{
					"msgType":   fmt.Sprintf("%T", msg),
					"nonceType": nonceType,
					"nonce":     nonce,
					"error":     err.Error(),
				})
				r.errCh <- fmt.Errorf("target message routing error: %w", err)

				// 停止处理目标链消息
				r.logger.Info("Target message processor stopped")
				return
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
	case *CreateBatchMsg, *BatchConfirmMsg, *RelaySetConfirmMsg:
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

	// 代币信息
	tokenPoint := 0
	tokenCount := len(r.tokens)

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			// 轮换选择代币
			token := r.tokens[tokenPoint]
			tokenPoint = (tokenPoint + 1) % tokenCount

			// 构建目标链批次
			msg := &CreateBatchMsg{
				Network: r.source.Config().Network,
				Token:   token.Symbol,
			}

			// 发送到目标链处理队列
			r.targetQueue <- msg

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

	ticker := time.NewTicker(30 * time.Second)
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

			// 在协程中处理错误（可能重启）
			r.handleError(context.Background(), err, nil)

		case <-r.ctx.Done():
			r.logger.Info("Error monitor stopped")
			return
		}
	}
}

// handleError 处理中继器的错误
func (r *Relayer) handleError(ctx context.Context, err error, metadata map[string]interface{}) {
	r.logger.Info("Handle relay error", map[string]any{
		"error":    err.Error(),
		"metadata": fmt.Sprintf("%v", metadata),
	})

	// TODO: 补充错误处理策略（发送邮件等）

	// 恢复策略1：精准快速恢复服务，当前仅自动重启
	// go func() {
	// 	r.logger.Info("==== Relayer restarting due to error ====")
	// 	if err := r.Restart(); err != nil {
	// 		panic(fmt.Errorf("Relayer failed to restart during exception recovery: %w", err))
	// 	}
	// 	r.logger.Info("==== Relayer restarted successfully ====")
	// }()

	// 恢复策略2：直接 panic 以便外部监控处理
	// fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
	// os.Exit(1)
	panic(fmt.Errorf("Relayer exception: %w", err))
}
