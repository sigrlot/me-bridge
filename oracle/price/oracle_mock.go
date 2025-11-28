package price

import (
	"context"
	"errors"
	"math/big"
	"sync"

	"github.com/st-chain/me-bridge/common"
)

// MockOracle 模拟价格预言机用于测试
type MockOracle struct {
	prices map[common.TokenType]*PriceData
	mu     sync.RWMutex
	err    error
}

// NewMockOracle 创建一个新的模拟价格预言机
func NewMockOracle() *MockOracle {
	return &MockOracle{
		prices: make(map[common.TokenType]*PriceData),
	}
}

func (m *MockOracle) Start() error { return nil }

func (m *MockOracle) Stop() error { return nil }

// GetPrice 获取指定代币的价格
func (m *MockOracle) GetPrice(ctx context.Context, token common.TokenType) (*PriceData, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.err != nil {
		return nil, m.err
	}

	priceData, ok := m.prices[token]
	if !ok {
		return nil, errors.New("token not found")
	}

	return priceData, nil
}

// SetPrice 设置指定代币的价格
func (m *MockOracle) SetPrice(token common.TokenType, priceData *PriceData) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prices[token] = priceData
}

// ClearPrice 清空指定代币的价格数据
func (m *MockOracle) ClearPrice(ctx context.Context, token common.TokenType) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.prices, token)
}

// GetPrices 批量获取指定代币的价格
func (m *MockOracle) GetPrices(ctx context.Context, tokens []common.TokenType) (map[common.TokenType]*PriceData, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.err != nil {
		return nil, m.err
	}

	prices := make(map[common.TokenType]*PriceData)
	for _, token := range tokens {
		priceData, ok := m.prices[token]
		if !ok {
			return nil, errors.New("token not found: " + string(token))
		}
		prices[token] = priceData
	}

	return prices, nil
}

// SetPrices 批量设置代币价格
func (m *MockOracle) SetPrices(prices map[common.TokenType]*PriceData) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for token, price := range prices {
		m.prices[token] = price
	}
}

// ClearPrices 批量清空指定代币的价格数据
func (m *MockOracle) ClearPrices(ctx context.Context, tokens []common.TokenType) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, token := range tokens {
		delete(m.prices, token)
	}
}

// SetError 设置模拟错误，用于测试错误处理
func (m *MockOracle) SetError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.err = err
}

// ClearError 清除错误设置
func (m *MockOracle) ClearError() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.err = nil
}

// EstimateValue 计算指定数量token的总价值
func (m *MockOracle) EstimateValue(token common.TokenType, amount *big.Float) (*big.Float, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.err != nil {
		return nil, m.err
	}

	tokenPrice, ok := m.prices[token]
	if !ok {
		return nil, errors.New("token not found")
	}

	// 计算总价值：amount * price
	value := new(big.Float).Mul(amount, tokenPrice.Price)
	return value, nil
}

// HasPrice 检查是否已设置指定代币的价格
func (m *MockOracle) HasPrice(token common.TokenType) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.prices[token]
	return ok
}
