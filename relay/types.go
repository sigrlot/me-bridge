package relay

import (
	"context"
	"math/big"
)

// Endpoint 是可跨链端点，包含监听器和执行器
type Endpoint interface {
	// Best 获取最新的 Listener 和 Executor
	Best() (Listener, Executor, error)
}

// Listener 负责监听源链上的跨链事件
type Listener interface {
	// Start 初始化监听器
	Start(errCh chan error) error

	// Subscribe 从指定高度开始监听，并将消息输出到消息通道
	Subscribe(ctx context.Context, fromHeight *big.Int, msgChan chan<- Message) error

	// Stop 停止监听
	Stop() error

	// Health 返回监听器健康状态
	Health() (*ListenerHealth, error)
}

// ListenerHealth 监听器健康状态
type ListenerHealth struct {
	ChainID       *big.Int // 链 ID
	CurrentHeight *big.Int // 当前处理到的区块高度
	IsHealthy     bool     // 是否健康
	Error         error    // 错误信息（如果有）
}

// Executor 负责在目标链上执行跨链交易
type Executor interface {
	// Start 初始化执行器（例如初始化 nonce、gas price）
	Start(errCh chan error) error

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
