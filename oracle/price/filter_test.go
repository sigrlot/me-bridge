package price

import (
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestPriceFilter_OutlierThreshold(t *testing.T) {
	filter := NewPriceFilter(0.1, 0)
	prices := []PricePoint{
		NewPricePoint("a", "", big.NewFloat(90), 1, time.Now()),
		NewPricePoint("b", "", big.NewFloat(100), 1, time.Now()), // 中位数
		NewPricePoint("c", "", big.NewFloat(110), 1, time.Now()),
		NewPricePoint("failing", "", big.NewFloat(89), 1, time.Now()),  // 异常偏离值
		NewPricePoint("failing", "", big.NewFloat(111), 1, time.Now()), // 异常偏离值
	}

	filtered, err := filter.Filter(prices)
	if err != nil {
		t.Fatalf("Filter failed: %v", err)
	}
	if len(filtered) != 3 {
		t.Fatalf("expected 3 prices after outlier removal, got %d", len(filtered))
	}
	for _, p := range filtered {
		if p.Exchange == "failing" {
			t.Fatalf("expected exchange 'failing' to be removed as outlier")
		}
	}
}

func TestPriceFilter_MinSources(t *testing.T) {
	filter := NewPriceFilter(0, 2)
	prices := []PricePoint{
		NewPricePoint("healthy", "", big.NewFloat(100), 1, time.Now()),
	}
	_, err := filter.Filter(prices)
	if err == nil || !strings.Contains(err.Error(), "insufficient price sources") {
		t.Fatalf("expected insufficient price sources error, got %v", err)
	}
}
