package relay

import (
	"context"
	"fmt"
	"math/big"

	"github.com/st-chain/me-bridge/log"
)

// Bridge 表示完整的双向跨链桥
type Bridge struct {
	name string

	// 双向通道
	tunnelAB tunnel // A链 → B链
	tunnelBA tunnel // B链 → A链

	logger *log.Logger
}

// BridgeHealth 桥接健康状态
type BridgeHealth struct {
	Name      string
	TunnelAB  *TunnelHealth
	TunnelBA  *TunnelHealth
	IsHealthy bool
}

// NewBridge 创建新的双向跨链桥
func NewBridge(name string, tunnelAB, tunnelBA tunnel) *Bridge {
	return &Bridge{
		name:     name,
		tunnelAB: tunnelAB,
		tunnelBA: tunnelBA,
		logger:   log.WithComponent("bridge-" + name),
	}
}

// Start 启动桥
func (b *Bridge) Start(ctx context.Context, heightAB, heightBA *big.Int) error {
	// 启动 A→B 通道
	if err := b.tunnelAB.Start(ctx, heightAB); err != nil {
		return fmt.Errorf("failed to start tunnel %s: %w", b.tunnelAB.Name(), err)
	}

	// 启动 B→A 通道
	if err := b.tunnelBA.Start(ctx, heightBA); err != nil {
		// 回滚：停止已启动的 A→B 通道
		b.tunnelAB.Stop()
		return fmt.Errorf("failed to start tunnel %s: %w", b.tunnelBA.Name(), err)
	}

	b.logger.Info("Bridge started", map[string]any{
		"name":     b.name,
		"tunnelAB": b.tunnelAB.Name(),
		"tunnelBA": b.tunnelBA.Name(),
	})

	return nil
}

// Stop 停止桥
func (b *Bridge) Stop() error {
	var errs []error

	// 停止两个通道
	if err := b.tunnelAB.Stop(); err != nil {
		errs = append(errs, fmt.Errorf("tunnel %s: %w", b.tunnelAB.Name(), err))
	}

	if err := b.tunnelBA.Stop(); err != nil {
		errs = append(errs, fmt.Errorf("tunnel %s: %w", b.tunnelBA.Name(), err))
	}

	b.logger.Info("Bridge stopped", map[string]any{"name": b.name})

	if len(errs) > 0 {
		return fmt.Errorf("errors stopping bridge: %v", errs)
	}
	return nil
}

// Health 返回桥的健康状态
func (b *Bridge) Health() (*BridgeHealth, error) {
	healthAB, err := b.tunnelAB.Health()
	if err != nil {
		return nil, fmt.Errorf("failed to get tunnel %s health: %w", b.tunnelAB.Name(), err)
	}

	healthBA, err := b.tunnelBA.Health()
	if err != nil {
		return nil, fmt.Errorf("failed to get tunnel %s health: %w", b.tunnelBA.Name(), err)
	}

	return &BridgeHealth{
		Name:      b.name,
		TunnelAB:  healthAB,
		TunnelBA:  healthBA,
		IsHealthy: healthAB.IsHealthy && healthBA.IsHealthy,
	}, nil
}

// Name 返回桥名称
func (b *Bridge) Name() string {
	return b.name
}
