package price

import (
	"context"
	"math/big"
	"sync"
	"time"
)

type MockExchange struct {
	BaseExchange

	healthy      bool
	healthyCalls int

	prices        map[string]*big.Float
	getPriceCalls int
	getPriceErr   error

	mu sync.RWMutex
}

func NewMockExchange(name string, weight float64, healthy bool, prices map[string]*big.Float) *MockExchange {
	return &MockExchange{
		BaseExchange: BaseExchange{
			name:   name,
			weight: weight,
		},
		healthy: healthy,
		prices:  prices,
	}
}

func (m *MockExchange) IsHealthy(ctx context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.healthyCalls++
	return m.healthy
}

func (m *MockExchange) SetHealthy(healthy bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.healthy = healthy
}

func (m *MockExchange) GetPrice(ctx context.Context, token string) (*PricePoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getPriceCalls++

	if m.getPriceErr != nil {
		return nil, m.getPriceErr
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

func (m *MockExchange) SetPrice(token string, price *big.Float) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.prices == nil {
		m.prices = make(map[string]*big.Float)
	}
	m.prices[token] = price
}

func (m *MockExchange) GetPriceCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.getPriceCalls
}

func (m *MockExchange) SetGetPriceErr(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getPriceErr = err
}
