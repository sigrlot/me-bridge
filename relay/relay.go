package relay

import (
	"context"
	"fmt"
	"math/big"

	"github.com/st-chain/me-bridge/log"
)

// Relay 表示完整的双向跨链中继器
type Relay struct {
	name string

	// 双向通道
	inTunnel  tunnel
	outTunnel tunnel

	logger *log.Logger
}

// RelayHealth 中继器健康状态
type RelayHealth struct {
	Name      string
	TunnelAB  *TunnelHealth
	TunnelBA  *TunnelHealth
	IsHealthy bool
}

// NewRelay 创建新的双向跨链中继器
func NewRelay(name string, tunnelAB, tunnelBA tunnel) *Relay {
	return &Relay{
		name:      name,
		inTunnel:  tunnelAB,
		outTunnel: tunnelBA,
		logger:    log.WithComponent("bridge-" + name),
	}
}

// Start 启动中继器
func (b *Relay) Start(ctx context.Context, heightAB, heightBA *big.Int) error {
	// 启动 A→B 通道
	if err := b.inTunnel.Start(ctx, heightAB); err != nil {
		return fmt.Errorf("failed to start tunnel %s: %w", b.inTunnel.Name(), err)
	}

	// 启动 B→A 通道
	if err := b.outTunnel.Start(ctx, heightBA); err != nil {
		// 回滚：停止已启动的 A→B 通道
		b.inTunnel.Stop()
		return fmt.Errorf("failed to start tunnel %s: %w", b.outTunnel.Name(), err)
	}

	b.logger.Info("Bridge started", map[string]any{
		"name":     b.name,
		"tunnelAB": b.inTunnel.Name(),
		"tunnelBA": b.outTunnel.Name(),
	})

	return nil
}

// Stop 停止中继器
func (b *Relay) Stop() error {
	var errs []error

	// 停止两个通道
	if err := b.inTunnel.Stop(); err != nil {
		errs = append(errs, fmt.Errorf("tunnel %s: %w", b.inTunnel.Name(), err))
	}

	if err := b.outTunnel.Stop(); err != nil {
		errs = append(errs, fmt.Errorf("tunnel %s: %w", b.outTunnel.Name(), err))
	}

	b.logger.Info("Bridge stopped", map[string]any{"name": b.name})

	if len(errs) > 0 {
		return fmt.Errorf("errors stopping bridge: %v", errs)
	}
	return nil
}

// Health 返回中继器的健康状态
func (b *Relay) Health() (*RelayHealth, error) {
	healthAB, err := b.inTunnel.Health()
	if err != nil {
		return nil, fmt.Errorf("failed to get tunnel %s health: %w", b.inTunnel.Name(), err)
	}

	healthBA, err := b.outTunnel.Health()
	if err != nil {
		return nil, fmt.Errorf("failed to get tunnel %s health: %w", b.outTunnel.Name(), err)
	}

	return &RelayHealth{
		Name:      b.name,
		TunnelAB:  healthAB,
		TunnelBA:  healthBA,
		IsHealthy: healthAB.IsHealthy && healthBA.IsHealthy,
	}, nil
}

// Name 返回中继器名称
func (b *Relay) Name() string {
	return b.name
}
