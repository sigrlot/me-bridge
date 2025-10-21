package relay

import (
	"context"
	"math/big"
)

// Listener 负责监听源链上的跨链事件
// TODO：增加链上状态接口
type Listener interface {
	// Start 开始监听，从指定高度开始
	// fromHeight: 起始区块高度
	// msgChan: 输出消息的通道
	Start(ctx context.Context, fromHeight *big.Int, msgChan chan<- Message) error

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
