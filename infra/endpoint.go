package infra

import (
	"fmt"
	"sync"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/oracle/price"
	"github.com/st-chain/me-bridge/relayer"
)

// ClientBuilder 定义了用于创建监听器和执行器的函数
type ClientBuilder func(client Node, oracle price.Oracle, conf *config.EndpointConfig) (relayer.Listener, relayer.Executor, error)

// Endpoint 代表一个网络端点，包含监听器和执行器
type Endpoint struct {
	cluster Cluster
	config  *config.EndpointConfig
	builder ClientBuilder

	currentClient   Node
	currentListener relayer.Listener
	currentExecutor relayer.Executor

	errCh  chan error
	mu     sync.RWMutex
	logger *log.Logger
}

// NewEndpoint 使用配置创建新的端点，并支持灵活的从集群中获取客户端
func NewEndpoint(clus Cluster, conf *config.EndpointConfig, builder ClientBuilder) *Endpoint {
	return &Endpoint{
		cluster: clus,
		config:  conf,
		builder: builder,
		logger:  log.WithComponent(fmt.Sprintf("%s-endpoint", conf.Network)),
	}
}

// Start 启动端点的集群监控
func (e *Endpoint) Start() error {
	e.logger.Info("Endpoint starting")

	if err := e.cluster.Start(); err != nil {
		return fmt.Errorf("failed to start cluster: %w", err)
	}

	e.logger.Info("Endpoint started")
	return nil
}

// Stop 关闭端点的监听器和执行器
func (e *Endpoint) Stop() error {
	e.logger.Info("Endpoint stopping")

	e.mu.Lock()
	listener := e.currentListener
	executor := e.currentExecutor
	e.mu.Unlock()

	// 关闭监听器和执行器
	if listener != nil {
		if err := listener.Close(); err != nil {
			return fmt.Errorf("failed to close listener: %w", err)
		}
	}
	if executor != nil {
		if err := executor.Close(); err != nil {
			return fmt.Errorf("failed to close executor: %w", err)
		}
	}

	// 停止集群监控
	if err := e.cluster.Stop(); err != nil {
		return fmt.Errorf("failed to stop cluster: %w", err)
	}

	e.logger.Info("Endpoint stopped")
	return nil
}

// GetSourceInfoProvide 返回源链信息提供器
func (e *Endpoint) GetSourceInfoProvide() (bool, relayer.SourceInfoProvide) {
	infoPrv, ok := e.currentClient.(relayer.SourceInfoProvide)

	return ok, infoPrv
}

// GetSourceStateManager 返回源链状态管理器
func (e *Endpoint) GetSourceStateManager() (bool, relayer.SourceStateManager) {
	stateMgr, ok := e.currentClient.(relayer.SourceStateManager)

	return ok, stateMgr
}

// Refresh 刷新端点的监听器和执行器
func (e *Endpoint) Refresh(errCh chan error) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.errCh = errCh

	// 关闭现有的监听器和执行器
	if e.currentListener != nil {
		if err := e.currentListener.Close(); err != nil {
			return fmt.Errorf("failed to close listener: %w", err)
		}
	}
	if e.currentExecutor != nil {
		if err := e.currentExecutor.Close(); err != nil {
			return fmt.Errorf("failed to close executor: %w", err)
		}
	}

	// 使用集群中的随机最佳节点重新创建监听器和执行器
	client := e.cluster.RandomBest()
	e.currentClient = client
	oracle, err := price.GetRootOracle()
	if err != nil {
		return fmt.Errorf("failed to get price oracle: %w", err)
	}
	e.currentListener, e.currentExecutor, err = e.builder(client, oracle, e.config)
	if err != nil {
		return fmt.Errorf("failed to build listener and executor: %w", err)
	}

	// 初始化监听器和执行器
	if err := e.currentListener.Init(e.errCh); err != nil {
		return fmt.Errorf("failed to initialize listener: %w", err)
	}
	if err := e.currentExecutor.Init(e.errCh); err != nil {
		return fmt.Errorf("failed to initialize executor: %w", err)
	}

	return nil
}

// Name 返回端点名称
func (e *Endpoint) Name() string {
	return e.config.Network + "-" + e.config.ChainID
}

// Config 返回端点配置
func (e *Endpoint) Config() *config.EndpointConfig {
	return e.config
}

func (e *Endpoint) Status() relayer.EndpointStatus {
	e.mu.RLock()
	listener := e.currentListener
	executor := e.currentExecutor
	e.mu.RUnlock()

	if listener == nil || executor == nil {
		return relayer.EndpointStatus{
			Name:      e.Name(),
			IsRunning: false,
		}
	}

	listenerStatue := listener.Status()
	executorStatus := executor.Status()

	return relayer.EndpointStatus{
		Name:      e.Name(),
		Listener:  listenerStatue,
		Executor:  executorStatus,
		IsRunning: listenerStatue.IsRunning.Load() && executorStatus.IsRunning.Load(),
	}
}

// Listener 获取当前监听器
func (e *Endpoint) Listener() relayer.Listener {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.currentListener
}

// Executor 获取当前执行器
func (e *Endpoint) Executor() relayer.Executor {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.currentExecutor
}
