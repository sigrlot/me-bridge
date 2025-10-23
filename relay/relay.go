package relay

import (
	"context"
	"fmt"
	"math/big"
	"sync"

	"github.com/st-chain/me-bridge/log"
)

// Relay 表示完整的双向跨链中继器
type Relay struct {
	name   string
	source Endpoint
	target Endpoint

	// 跨入通道管理
	inTunnel tunnel
	inCtx    context.Context
	inCancel context.CancelFunc
	inErrCh  chan error

	// 跨出通道管理
	outTunnel tunnel
	outCtx    context.Context
	outCancel context.CancelFunc
	outErrCh  chan error

	// 生命周期
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	logger *log.Logger
}

// RelayHealth 中继器健康状态
type RelayHealth struct {
	Name      string
	InTunnel  *TunnelHealth
	OutTunnel *TunnelHealth
	IsHealthy bool
}

// NewRelay 创建新的双向跨链中继器
func NewRelay(name string, source, target Endpoint) *Relay {
	return &Relay{
		name:   name,
		source: source,
		target: target,
		logger: log.WithComponent("relay-" + name),
	}
}

// Start 启动中继器
func (r *Relay) Start(ctx context.Context, heightAB, heightBA *big.Int) error {
	r.ctx, r.cancel = context.WithCancel(ctx)

	// 获取最佳的监听器和执行器
	inListener, inExecutor, err := r.source.Best()
	if err != nil {
		return fmt.Errorf("failed to get best endpoint from source: %w", err)
	}

	// 获取最佳的监听器和执行器
	outListener, outExecutor, err := r.target.Best()
	if err != nil {
		return fmt.Errorf("failed to get best endpoint from target: %w", err)
	}

	// 创建跨入通道
	r.inErrCh = make(chan error, 10)
	r.inTunnel = NewTunnel("in-tunnel", inListener, outExecutor, r.inErrCh)
	r.inTunnel.Start(r.ctx)
	if err := r.inTunnel.Start(r.ctx); err != nil {
		return fmt.Errorf("failed to start tunnel %s: %w", r.inTunnel.Name(), err)
	}

	// 创建跨出通道
	r.outErrCh = make(chan error, 10)
	r.outTunnel = NewTunnel("out-tunnel", outListener, inExecutor, r.outErrCh)
	if err := r.outTunnel.Start(r.ctx); err != nil {
		return fmt.Errorf("failed to start tunnel %s: %w", r.outTunnel.Name(), err)
	}

	// 启动错误监听协程
	r.wg.Add(2)
	go r.monitorInErrors()
	go r.monitorOutErrors()

	r.logger.Info("Relay started", map[string]any{
		"name":      r.name,
		"inTunnel":  r.inTunnel.Name(),
		"outTunnel": r.outTunnel.Name(),
	})

	return nil
}

// Stop 停止中继器
func (r *Relay) Stop() error {
	// 取消上下文，停止监听协程
	if r.cancel != nil {
		r.cancel()
	}

	var errs []error

	// 停止两个通道
	if err := r.inTunnel.Stop(); err != nil {
		errs = append(errs, fmt.Errorf("tunnel %s: %w", r.inTunnel.Name(), err))
	}

	if err := r.outTunnel.Stop(); err != nil {
		errs = append(errs, fmt.Errorf("tunnel %s: %w", r.outTunnel.Name(), err))
	}

	// 关闭错误通道
	close(r.inErrCh)
	close(r.outErrCh)

	// 等待所有监听协程退出
	r.wg.Wait()

	r.logger.Info("Relay stopped", map[string]any{"name": r.name})

	if len(errs) > 0 {
		return fmt.Errorf("errors stopping relay: %v", errs)
	}
	return nil
}

// buildInTunnel 创建跨入通道
func (r *Relay) buildInTunnel() error {
	// 停止旧的通道
	if r.inTunnel != nil {
		if err := r.inTunnel.Stop(); err != nil {
			r.logger.Warn("Failed to stop old in tunnel", map[string]any{"error": err})
		}
	}

	// 获取最佳的监听器和执行器
	inListener, _, err := r.source.Best()
	if err != nil {
		return fmt.Errorf("failed to get best endpoint from source: %w", err)
	}

	// 获取最佳的监听器和执行器
	_, outExecutor, err := r.target.Best()
	if err != nil {
		return fmt.Errorf("failed to get best endpoint from target: %w", err)
	}

	// 创建跨入通道
	r.inErrCh = make(chan error, 10)
	r.inTunnel = NewTunnel("in-tunnel", inListener, outExecutor, r.inErrCh)
	if err := r.inTunnel.Start(r.ctx); err != nil {
		return fmt.Errorf("failed to start tunnel %s: %w", r.inTunnel.Name(), err)
	}

	// 启动错误监听协程
	r.wg.Add(1)
	go r.monitorInErrors()

	r.logger.Info("In tunnel built and start successfully", map[string]any{
		"tunnel": r.inTunnel.Name(),
	})

	return nil
}

// buildOutTunnel 重建跨出通道
func (r *Relay) buildOutTunnel() error {
	// 停止旧的通道
	if r.outTunnel != nil {
		if err := r.outTunnel.Stop(); err != nil {
			r.logger.Warn("Failed to stop old out tunnel", map[string]any{"error": err})
		}
	}

	// 获取最佳的执行器
	_, inExecutor, err := r.source.Best()
	if err != nil {
		return fmt.Errorf("failed to get best endpoint from source: %w", err)
	}

	// 获取最佳的监听器
	outListener, _, err := r.target.Best()
	if err != nil {
		return fmt.Errorf("failed to get best endpoint from target: %w", err)
	}

	// 创建跨出通道
	r.outErrCh = make(chan error, 10)
	r.outTunnel = NewTunnel("out-tunnel", outListener, inExecutor, r.outErrCh)
	if err := r.outTunnel.Start(r.ctx); err != nil {
		return fmt.Errorf("failed to start tunnel %s: %w", r.outTunnel.Name(), err)
	}

	// 启动错误监听协程
	r.wg.Add(1)
	go r.monitorOutErrors()

	r.logger.Info("Out tunnel built and start successfully", map[string]any{
		"tunnel": r.outTunnel.Name(),
	})

	return nil
}

// monitorInErrors 监听跨入通道的错误并尝试重建
func (r *Relay) monitorInErrors() {
	defer r.wg.Done()

	for {
		select {
		case err, ok := <-r.inErrCh:
			if !ok {
				r.logger.Info("In tunnel error channel closed")
				return
			}

			r.logger.Error("In tunnel error received", map[string]any{
				"tunnel": r.inTunnel.Name(),
				"error":  err,
			})

			// 尝试重建跨入通道
			// TODO: 创建HandleError方法
			if rebuildErr := r.buildInTunnel(); rebuildErr != nil {
				r.logger.Error("Failed to rebuild in tunnel", map[string]any{
					"error": rebuildErr,
				})
			}

		case <-r.ctx.Done():
			r.logger.Info("In tunnel error monitor stopped")
			return
		}
	}
}

// monitorOutErrors 监听跨出通道的错误并尝试重建
func (r *Relay) monitorOutErrors() {
	defer r.wg.Done()

	for {
		select {
		case err, ok := <-r.outErrCh:
			if !ok {
				r.logger.Info("Out tunnel error channel closed")
				return
			}

			r.logger.Error("Out tunnel error received", map[string]any{
				"tunnel": r.outTunnel.Name(),
				"error":  err,
			})

			// 尝试重建跨出通道
			// TODO: 创建HandleError方法
			if rebuildErr := r.buildOutTunnel(); rebuildErr != nil {
				r.logger.Error("Failed to rebuild out tunnel", map[string]any{
					"error": rebuildErr,
				})
			}

		case <-r.ctx.Done():
			r.logger.Info("Out tunnel error monitor stopped")
			return
		}
	}
}

// Health 返回中继器的健康状态
func (r *Relay) Health() (*RelayHealth, error) {
	healthAB, err := r.inTunnel.Health()
	if err != nil {
		return nil, fmt.Errorf("failed to get tunnel %s health: %w", r.inTunnel.Name(), err)
	}

	healthBA, err := r.outTunnel.Health()
	if err != nil {
		return nil, fmt.Errorf("failed to get tunnel %s health: %w", r.outTunnel.Name(), err)
	}

	return &RelayHealth{
		Name:      r.name,
		InTunnel:  healthAB,
		OutTunnel: healthBA,
		IsHealthy: healthAB.IsHealthy && healthBA.IsHealthy,
	}, nil
}

// Name 返回中继器名称
func (r *Relay) Name() string {
	return r.name
}
