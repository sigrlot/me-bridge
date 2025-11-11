package infra

import "sync"

var _ Cluster = (*MockCluster)(nil)

// MockCluster 是 cluster 接口的 mock 实现
type MockCluster struct {
	node Node
}

func (m *MockCluster) Nodes() []Node {
	return []Node{m.node}
}

func (m *MockCluster) SetNodes(nodes []Node) {
	if len(nodes) > 0 {
		m.node = nodes[0]
	}
}

func (m *MockCluster) CurrentBest() Node {
	return m.node
}

func (m *MockCluster) RandomBest() Node {
	return m.node
}

func (m *MockCluster) SetRandomBest(node Node) {
	m.node = node
}

func (m *MockCluster) Start() error {
	// 模拟 BaseCluster 的行为，初始化所有节点
	for _, node := range m.Nodes() {
		if err := node.Init(); err != nil {
			return err
		}
	}
	return nil
}

func (m *MockCluster) Stop() error {
	// 模拟 BaseCluster 的行为，关闭所有节点
	for _, node := range m.Nodes() {
		if err := node.Close(); err != nil {
			return err
		}
	}
	return nil
}

func NewMockCluster(node Node) *MockCluster {
	return &MockCluster{node: node}
}

// MockNode 是 Node 接口的 mock 实现
type MockNode struct {
	mu           sync.RWMutex
	name         string
	latestHeight uint64
	initErr      error
	closeErr     error
	initCalled   bool
	closeCalled  bool
}

// NewMockNode 创建一个新的 MockNode
func NewMockNode(name string, height uint64) *MockNode {
	return &MockNode{
		name:         name,
		latestHeight: height,
	}
}

// Init 初始化节点
func (m *MockNode) Init() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.initCalled = true
	return m.initErr
}

// InitCalled 返回 Init 是否被调用过
func (m *MockNode) InitCalled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.initCalled
}

// SetInitError 设置 Init 方法返回的错误
func (m *MockNode) SetInitError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.initErr = err
}

// Close 关闭节点
func (m *MockNode) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.closeCalled = true
	return m.closeErr
}

// CloseCalled 返回 Close 是否被调用过
func (m *MockNode) CloseCalled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.closeCalled
}

// SetCloseError 设置 Close 方法返回的错误
func (m *MockNode) SetCloseError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.closeErr = err
}

// Name 返回节点名称
func (m *MockNode) Name() string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.name
}

// LatestHeight 返回最新高度
func (m *MockNode) LatestHeight() uint64 {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.latestHeight
}

// SetLatestHeight 设置最新高度
func (m *MockNode) SetLatestHeight(height uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.latestHeight = height
}
