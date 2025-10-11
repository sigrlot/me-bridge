package price

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestPriceFilter_MaxAge(t *testing.T) {
	exchange := NewMockExchange("mock", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(100)})
	oracle := NewPriceOracle([]string{TokenTRON}, []Exchange{exchange}, &PriceFilter{
		MaxAge:           time.Hour,
		OutlierThreshold: 1,
		MinSources:       1,
		MaxPriceChange:   0,
	}, time.Hour)

	ctx := context.Background()
	if err := oracle.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer oracle.Stop()

	// 初始价格为100
	price, err := oracle.GetPrice(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("GetPrice failed on first call: %v", err)
	}
	if price.Price.Cmp(big.NewFloat(100)) != 0 {
		t.Fatalf("expected price 100 on first call, got %s", price.Price.String())
	}

	// 强制缓存过期
	oracle.cacheMutex.Lock()
	oracle.priceCache[TokenTRON].Timestamp = time.Now().Add(-time.Hour * 2)
	oracle.cacheMutex.Unlock()

	// 价格更新为200
	exchange.SetPrice(TokenTRON, big.NewFloat(200))
	price, err = oracle.GetPrice(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("GetPrice failed after cache expiry: %v", err)
	}
	if price.Price.Cmp(big.NewFloat(200)) != 0 {
		t.Fatalf("expected price 200 after cache expiry, got %s", price.Price.String())
	}
}

func TestPriceFilter_OutlierThreshold(t *testing.T) {
	oracle := NewPriceOracle(nil, nil, &PriceFilter{
		MaxAge:           time.Minute,
		OutlierThreshold: 0.1,
		MinSources:       1,
		MaxPriceChange:   0,
	}, time.Minute)

	prices := []PricePoint{
		NewPricePoint("a", "", big.NewFloat(90), 1, time.Now()),
		NewPricePoint("b", "", big.NewFloat(100), 1, time.Now()), // 中位数
		NewPricePoint("c", "", big.NewFloat(110), 1, time.Now()),
		NewPricePoint("failing", "", big.NewFloat(89), 1, time.Now()),  // 异常偏离值
		NewPricePoint("failing", "", big.NewFloat(111), 1, time.Now()), // 异常偏离值
	}

	prices = oracle.removeOutliers(prices)
	if len(prices) != 3 {
		t.Fatalf("expected 3 prices after outlier removal, got %d", len(prices))
	}
	for _, p := range prices {
		if p.Exchange == "failing" {
			t.Fatalf("expected exchange 'failing' to be removed as outlier")
		}
	}
}

func TestPriceFilter_MinSources(t *testing.T) {
	healthy := NewMockExchange("healthy", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(10)})
	unhealthy := NewMockExchange("unhealthy", 1, false, map[string]*big.Float{TokenTRON: big.NewFloat(20)})
	oracle := NewPriceOracle([]string{TokenTRON, TokenBNB}, []Exchange{healthy, unhealthy}, &PriceFilter{
		MaxAge:           time.Minute,
		OutlierThreshold: 1,
		MinSources:       2,
		MaxPriceChange:   0,
	}, time.Minute)

	_, err := oracle.updatePrice(context.Background(), TokenTRON)
	if err == nil || !strings.Contains(err.Error(), "insufficient price sources") {
		t.Fatalf("expected no prices fetched error, got %v", err)
	}
}
