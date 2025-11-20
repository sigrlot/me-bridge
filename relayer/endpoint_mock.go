package relayer

import (
	"math/big"
)

// MockListener 是 Listener 接口的 mock 实现
type MockListener struct {
	name      string
	initErr   error
	closeErr  error
	status    *ListenerStatus
	initCount int
}

func NewMockListener(name string) *MockListener {
	status := &ListenerStatus{Name: name}
	status.IsRunning.Store(true)
	return &MockListener{
		name:   name,
		status: status,
	}
}

func (m *MockListener) Init(errCh chan error) error {
	m.initCount++
	return m.initErr
}

func (m *MockListener) Subscribe(fromHeight uint64, msgChan chan<- Message) error {
	return nil
}

func (m *MockListener) Status() ListenerStatus {
	return *m.status
}

func (m *MockListener) Close() error {
	return m.closeErr
}

func (m *MockListener) SetInitError(err error) {
	m.initErr = err
}

func (m *MockListener) SetCloseError(err error) {
	m.closeErr = err
}

// MockExecutor 是 Executor 接口的 mock 实现
type MockExecutor struct {
	name      string
	initErr   error
	closeErr  error
	status    *ExecutorStatus
	initCount int
}

func NewMockExecutor(name string) *MockExecutor {
	status := &ExecutorStatus{Name: name, Address: "0x123"}
	balance := big.NewInt(1000000)
	status.Balance.Store(&balance)
	status.IsRunning.Store(true)
	return &MockExecutor{
		name:   name,
		status: status,
	}
}

func (m *MockExecutor) Init(errCh chan error) error {
	m.initCount++
	return m.initErr
}

func (m *MockExecutor) Execute(msg Message) error {
	return nil
}

func (m *MockExecutor) Status() ExecutorStatus {
	return *m.status
}

func (m *MockExecutor) Close() error {
	return m.closeErr
}

func (m *MockExecutor) SetInitError(err error) {
	m.initErr = err
}

func (m *MockExecutor) SetCloseError(err error) {
	m.closeErr = err
}

// MockStateManager 是 StateManager 接口的 mock 实现
type MockStateManager struct {
	name string
}

func NewMockStateManager(name string) *MockStateManager {
	return &MockStateManager{name: name}
}

func (m *MockStateManager) GetStartPoints() (height uint64, remoteHeight uint64, err error) {
	return 100, 200, nil
}

func (m *MockStateManager) Init() error {
	return nil
}

func (m *MockStateManager) Close() error {
	return nil
}

func (m *MockStateManager) Name() string {
	return m.name
}

func (m *MockStateManager) LatestHeight() uint64 {
	return 1000
}

func (m *MockStateManager) GetName() string {
	return m.name
}
