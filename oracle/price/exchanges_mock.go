package price

import (
	"context"
	"math/big"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/common"
)

type MockExchange struct {
	BaseExchange

	healthy      bool
	healthyCalls int

	prices        map[common.TokenType]*big.Float
	getPriceCalls int

	mu  sync.RWMutex
	err error
}

// NewMockExchange 创建一个新的模拟交易所
func NewMockExchange(name string, weight float64, healthy bool, prices map[common.TokenType]*big.Float) *MockExchange {
	return &MockExchange{
		BaseExchange: BaseExchange{
			name:   name,
			weight: weight,
		},
		healthy: healthy,
		prices:  prices,
	}
}

// IsHealthy 检查交易所是否健康
func (m *MockExchange) IsHealthy(ctx context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.healthyCalls++
	return m.healthy
}

// SetHealthy 设置交易所的健康状态
func (m *MockExchange) SetHealthy(healthy bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.healthy = healthy
}

// GetPrice 获取指定代币的价格
func (m *MockExchange) GetPrice(ctx context.Context, token common.TokenType) (*PricePoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.getPriceCalls++

	if m.err != nil {
		return nil, m.err
	}

	price := m.prices[token]
	if price == nil {
		price = big.NewFloat(0) // Default price if token not found
	}

	return &PricePoint{
		Exchange:  m.name,
		Token:     token,
		Price:     price,
		Timestamp: time.Now(),
		Weight:    m.weight,
	}, nil
}

// SetPrice 设置指定代币的价格
func (m *MockExchange) SetPrice(token common.TokenType, price *big.Float) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.prices == nil {
		m.prices = make(map[common.TokenType]*big.Float)
	}
	m.prices[token] = price
}

// GetHealthyCount 获取健康检查调用次数
func (m *MockExchange) GetPriceCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.getPriceCalls
}

// SetError 设置模拟交易所的错误状态
func (m *MockExchange) SetError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.err = err
}
