package relay

import (
	"context"
	"math/big"
)

// Executor 负责在目标链上执行跨链交易
type Executor interface {
	// Start 初始化执行器（例如初始化 nonce、gas price）
	Start(ctx context.Context) error

	// Execute 执行单个跨链消息
	Execute(ctx context.Context, msg Message) error

	// Stop 停止执行器
	Stop() error

	// Health 返回执行器健康状态
	Health() (*ExecutorHealth, error)
}

// ExecutorHealth 执行器健康状态
type ExecutorHealth struct {
	ChainID      *big.Int // 链 ID
	CurrentNonce uint64   // 当前 nonce
	Balance      *big.Int // 账户余额
	IsHealthy    bool     // 是否健康
	Error        error    // 错误信息（如果有）
}
