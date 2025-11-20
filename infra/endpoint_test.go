package infra

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/oracle/price"
	"github.com/st-chain/me-bridge/relayer"
)

// TestNewEndpoint 测试创建新的 Endpoint
func TestNewEndpoint(t *testing.T) {
	mockCluster := &MockCluster{node: NewMockNode("test-node", 100)}
	conf := &config.EndpointConfig{
		Network: "ethereum",
		ChainID: "1",
	}

	builder := func(client Node, oracle price.Oracle, c *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
		return relayer.NewMockListener("test-listener"), relayer.NewMockExecutor("test-executor"), nil
	}

	endpoint := NewEndpoint(mockCluster, conf, builder)

	if endpoint == nil {
		t.Fatal("expected endpoint to be created")
	}

	if endpoint.cluster != mockCluster {
		t.Error("cluster not set correctly")
	}

	if endpoint.config.Network != "ethereum" {
		t.Errorf("expected network to be 'ethereum', got %s", endpoint.config.Network)
	}

	if endpoint.builder == nil {
		t.Error("builder not set")
	}
}

// TestEndpoint_Name 测试 Endpoint 的名称
func TestEndpoint_Name(t *testing.T) {
	tests := []struct {
		network string
		chainID string
		want    string
	}{
		{"ethereum", "1", "ethereum-1"},
		{"bsc", "56", "bsc-56"},
		{"tron", "137", "tron-137"},
	}

	for _, testCase := range tests {
		t.Run(testCase.want, func(testingT *testing.T) {
			mockCluster := &MockCluster{node: NewMockNode("test-node", 100)}
			conf := &config.EndpointConfig{
				Network: testCase.network,
				ChainID: testCase.chainID,
			}

			builder := func(client Node, oracle price.Oracle, c *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
				return relayer.NewMockListener("listener"), relayer.NewMockExecutor("executor"), nil
			}

			endpoint := NewEndpoint(mockCluster, conf, builder)
			got := endpoint.Name()

			if got != testCase.want {
				testingT.Errorf("Name() = %s, want %s", got, testCase.want)
			}
		})
	}
}

// TestEndpoint_Config 测试 Endpoint 的配置返回值
func TestEndpoint_Config(t *testing.T) {
	conf := &config.EndpointConfig{
		Network: "ethereum",
		ChainID: "1",
		Timeout: 30,
	}

	endpoint := NewEndpoint(nil, conf, nil)
	got := endpoint.Config()

	if got.Network != conf.Network {
		t.Errorf("Config().Network = %s, want %s", got.Network, conf.Network)
	}

	if got.ChainID != conf.ChainID {
		t.Errorf("Config().ChainID = %s, want %s", got.ChainID, conf.ChainID)
	}

	if got.Timeout != conf.Timeout {
		t.Errorf("Config().Timeout = %d, want %d", got.Timeout, conf.Timeout)
	}
}

// TestEndpoint_Refresh 测试 Endpoint 的 Refresh 方法
func TestEndpoint_Refresh(t *testing.T) {
	var inputNode Node
	var inputOracle price.Oracle
	var inputConfig *config.EndpointConfig

	// 准备：设置全局价格预言机
	oracle := price.NewMockOracle()
	price.SetRootOracle(oracle)
	defer price.SetRootOracle(nil)

	// 创建节点
	node := NewMockNode("node", 100)

	// 创建集群
	cluster := NewMockCluster(node)

	// 创建测试builder，记录传入的节点
	builder := func(clientNode Node, priceOracle price.Oracle, endpointConfig *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
		inputNode = clientNode
		inputOracle = priceOracle
		inputConfig = endpointConfig
		return relayer.NewMockListener("listener"), relayer.NewMockExecutor("executor"), nil
	}

	// 创建 Endpoint
	endpoint := NewEndpoint(cluster, &config.EndpointConfig{Type: "test"}, builder)

	// 刷新集群
	errCh := make(chan error, 1)
	err := endpoint.Refresh(errCh)
	if err != nil {
		t.Fatalf("first Refresh() failed: %v", err)
	}

	// 验证 builder 被调用，且传入了正确的参数
	if inputNode != node {
		t.Errorf("expected node to be passed to builder")
	}
	if inputOracle != oracle {
		t.Errorf("expected oracle to be passed to builder")
	}
	if inputConfig.Type != "test" {
		t.Errorf("expected config to be passed to builder")
	}
}

// TestEndpoint_ConcurrentRefresh 测试并发调用 Refresh 方法
func TestEndpoint_ConcurrentRefresh(t *testing.T) {
	price.SetRootOracle(price.NewMockOracle())
	defer price.SetRootOracle(nil)

	cluster := &MockCluster{node: NewMockNode("test-node", 100)}
	conf := &config.EndpointConfig{
		Network: "ethereum",
		ChainID: "1",
	}

	var callCount atomic.Int32
	builder := func(client Node, oracle price.Oracle, c *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
		callCount.Add(1)
		return relayer.NewMockListener("listener"), relayer.NewMockExecutor("executor"), nil
	}

	endpoint := NewEndpoint(cluster, conf, builder)

	// 并发刷新
	done := make(chan bool)
	for i := 0; i < 5; i++ {
		go func() {
			errCh := make(chan error, 1)
			endpoint.Refresh(errCh)
			done <- true
		}()
	}

	// 等待所有 goroutine 完成
	for i := 0; i < 5; i++ {
		<-done
	}

	// 验证 builder 被调用了 5 次
	if callCount.Load() != 5 {
		t.Errorf("expected builder to be called 5 times, got %d", callCount.Load())
	}
}

// TestEndpoint_Refresh_Error 测试 Refresh 时返回错误
func TestEndpoint_Refresh_Error(t *testing.T) {
	price.SetRootOracle(price.NewMockOracle())
	defer price.SetRootOracle(nil)

	cluster := &MockCluster{node: NewMockNode("test-node", 100)}
	conf := &config.EndpointConfig{
		Network: "ethereum",
		ChainID: "1",
	}

	// 创建一个返回错误的 builder
	expectedErr := errors.New("builder error")
	builder := func(client Node, oracle price.Oracle, c *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
		return nil, nil, expectedErr
	}

	endpoint := NewEndpoint(cluster, conf, builder)

	errCh := make(chan error, 1)
	err := endpoint.Refresh(errCh)
	if err == nil {
		t.Fatal("expected error from Refresh()")
	}

	// 验证错误是否为预期错误
	if !errors.Is(err, expectedErr) {
		t.Errorf("expected error %v, got %v", expectedErr, err)
	}
}

// TestEndpoint_Listener 测试 Endpoint 的 Listener 方法
func TestEndpoint_Listener(t *testing.T) {
	endpoint := NewEndpoint(nil, &config.EndpointConfig{}, nil)
	listener := relayer.NewMockListener("test-listener")
	endpoint.currentListener = listener

	got := endpoint.Listener()
	if got != listener {
		t.Error("Listener() returned wrong listener")
	}
}

// TestEndpoint_Executor 测试 Endpoint 的 Executor 方法
func TestEndpoint_Executor(t *testing.T) {
	endpoint := NewEndpoint(nil, &config.EndpointConfig{}, nil)
	executor := relayer.NewMockExecutor("test-executor")
	endpoint.currentExecutor = executor

	got := endpoint.Executor()
	if got != executor {
		t.Error("Executor() returned wrong executor")
	}
}

// TestEndpoint_Status 测试 Endpoint 的 Status 方法
func TestEndpoint_Status(t *testing.T) {
	cluster := &MockCluster{node: NewMockNode("test-node", 100)}
	conf := &config.EndpointConfig{
		Network: "ethereum",
		ChainID: "1",
	}

	listener := relayer.NewMockListener("test-listener")
	executor := relayer.NewMockExecutor("test-executor")

	builder := func(client Node, oracle price.Oracle, c *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
		return listener, executor, nil
	}

	endpoint := NewEndpoint(cluster, conf, builder)
	endpoint.currentListener = listener
	endpoint.currentExecutor = executor

	status := endpoint.Status()

	expectedName := "ethereum-1"
	if status.Name != expectedName {
		t.Errorf("Status().Name = %s, want %s", status.Name, expectedName)
	}

	if status.Listener.Name != "test-listener" {
		t.Errorf("Status().Listener.Name = %s, want test-listener", status.Listener.Name)
	}

	if status.Executor.Name != "test-executor" {
		t.Errorf("Status().Executor.Name = %s, want test-executor", status.Executor.Name)
	}

	if !status.IsRunning {
		t.Error("expected Status().IsRunning to be true")
	}
}

// TestEndpoint_StartStop 测试终端的启动和停止
func TestEndpoint_StartStop(t *testing.T) {
	node := NewMockNode("test-node", 100)
	cluster := NewMockCluster(node)
	conf := &config.EndpointConfig{
		Network: "ethereum",
		ChainID: "1",
	}

	listener := relayer.NewMockListener("test-listener")
	executor := relayer.NewMockExecutor("test-executor")

	builder := func(client Node, oracle price.Oracle, c *config.EndpointConfig) (relayer.Listener, relayer.Executor, error) {
		return listener, executor, nil
	}

	endpoint := NewEndpoint(cluster, conf, builder)

	// 启动
	if err := endpoint.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	// 验证初始化
	if !node.InitCalled() {
		t.Error("expected node.Init() to be called")
	}

	// 设置 listener 和 executor
	endpoint.currentListener = listener
	endpoint.currentExecutor = executor

	// 停止
	if err := endpoint.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}

	// 验证清理
	if !node.CloseCalled() {
		t.Error("expected node.Close() to be called")
	}
}

// TestEndpoint_GetStateManager 测试 GetStateManager 方法
func TestEndpoint_GetStateManager(t *testing.T) {
	endpoint := NewEndpoint(nil, &config.EndpointConfig{}, nil)

	// 测试不支持状态管理器的节点
	mockNode := NewMockNode("test-node", 100)
	endpoint.currentClient = mockNode

	ok, stateMgr := endpoint.GetStateManager()
	if ok {
		t.Error("expected GetStateManager to return false for non-StateManager node")
	}
	if stateMgr != nil {
		t.Error("expected stateMgr to be nil for non-StateManager node")
	}

	// 测试支持状态管理器的节点
	mockStateMgr := relayer.NewMockStateManager("test-state-manager")
	endpoint.currentClient = mockStateMgr

	ok, stateMgr = endpoint.GetStateManager()
	if !ok {
		t.Error("expected GetStateManager to return true for StateManager node")
	}
	if stateMgr != mockStateMgr {
		t.Error("expected stateMgr to be the mock state manager")
	}
}
