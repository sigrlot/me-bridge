package relayer

import (
	"math/big"
	"sync/atomic"

	"github.com/st-chain/me-bridge/config"
)

// Endpoint 是跨链端点，包含监听器和执行器
type Endpoint interface {
	// Name 返回端点名称
	Name() string

	// Config 返回端点配置
	Config() *config.EndpointConfig

	// GetStateManager 返回状态管理器
	GetStateManager() (bool, StateManager)

	// Refresh 刷新当前 Listener 和 Executor
	Refresh(errCh chan error) error

	// Status 返回端点状态
	Status() EndpointStatus

	// Listener 获取当前的 Listener
	Listener() Listener

	// Executor 获取当前的 Executor
	Executor() Executor

	// Start 启动端点
	Start() error

	// Stop 停止端点
	Stop() error
}

// EndpointStatus 跨链端点状态
type EndpointStatus struct {
	Name      string         // 端点名称
	Listener  ListenerStatus // 监听器健康状态
	Executor  ExecutorStatus // 执行器健康状态
	IsRunning bool           // 是否健康
}

// StateManager 管理跨链状态
type StateManager interface {
	// GetRemoteInfo 返回远端信息
	GetRemoteInfo() (network string)

	// GetStartPoints 获取当前链上已确认的跨链区块状态
	GetStartPoints() (height uint64, remoteHeight uint64, err error)
}

// Listener 负责监听源链上的跨链事件
type Listener interface {
	// Init 初始化监听器
	Init(errCh chan error) error

	// Subscribe 从指定高度开始监听，并将消息输出到消息通道
	Subscribe(fromHeight uint64, msgChan chan<- Message) error

	// Status 返回监听器状态
	Status() ListenerStatus

	// Close 关闭监听器
	Close() error
}

// ListenerStatus 监听器状态
type ListenerStatus struct {
	Name         string        // 监听器名称（不可变，无需保护）
	Height       atomic.Uint64 // 当前监听到的区块高度
	RelayerNonce atomic.Uint64 // 当前处理到的跨链中继器 nonce
	EventNonce   atomic.Uint64 // 当前处理到的跨入消息 nonce
	BatchNonce   atomic.Uint64 // 当前处理到的跨出批次 nonce
	IsRunning    atomic.Bool   // 是否健康
}

// Executor 负责在目标链上执行跨链交易
type Executor interface {
	// Init 初始化执行器
	Init(errCh chan error) error

	// Execute 执行单个跨链消息
	Execute(msg Message) error

	// Status 返回执行器健康状态
	Status() ExecutorStatus

	// Close 关闭执行器
	Close() error
}

// ExecutorStatus 执行器健康状态
type ExecutorStatus struct {
	Name         string                   // 执行器名称
	Height       atomic.Uint64            // 当前处理到的区块高度
	Address      string                   // 发送交易的账户地址
	Balance      atomic.Pointer[*big.Int] // 发送交易的账户余额
	Nonce        atomic.Uint64            // 发送交易的账户nonce（由Executor自行维护，非链上nonce）
	RelayerNonce atomic.Uint64            // 当前处理到的跨链中继器 nonce
	EventNonce   atomic.Uint64            // 当前处理到的跨入消息 nonce
	BatchNonce   atomic.Uint64            // 当前处理到的跨出批次 nonce
	IsRunning    atomic.Bool              // 是否健康
}
