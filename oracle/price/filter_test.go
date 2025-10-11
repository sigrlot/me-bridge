package price

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestPriceFilter_OutlierThreshold(t *testing.T) {
	oracle := NewPriceOracle(nil, nil, &PriceFilter{
		OutlierThreshold: 0.1,
		MinSources:       1,
		MaxPriceChange:   0,
	}, time.Minute, time.Minute)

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
		OutlierThreshold: 1,
		MinSources:       2,
		MaxPriceChange:   0,
	}, time.Minute, time.Minute)

	_, err := oracle.updatePrice(context.Background(), TokenTRON)
	if err == nil || !strings.Contains(err.Error(), "insufficient price sources") {
		t.Fatalf("expected no prices fetched error, got %v", err)
	}
}
