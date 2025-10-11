package price

import (
	"context"
	"math"
	"math/big"
	"testing"
	"time"
)

func waitForCondition(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met within timeout")
}

func TestPriceOracle_StartAndStop(t *testing.T) {
	mock := NewMockExchange("mock", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(100)})
	oracle := NewPriceOracle([]string{TokenTRON}, []Exchange{mock}, &PriceFilter{
		MaxAge:           time.Minute,
		OutlierThreshold: 1,
		MinSources:       1,
		MaxPriceChange:   1,
	}, 10*time.Millisecond)

	// 启动预言机
	ctx := context.Background()
	if err := oracle.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// 确定预言机已经运行，并持续获取交易所价格
	waitForCondition(t, 500*time.Millisecond, func() bool {
		return mock.GetPriceCount() > 1
	})

	// 停止预言机
	if err := oracle.Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	// 100毫秒内需要收到Done信号
	select {
	case <-oracle.ctx.Done():
	case <-time.After(100 * time.Millisecond):
		t.Fatal("expected oracle context to be canceled after Stop")
	}
}

func TestPriceOracle_GetPrice(t *testing.T) {
	exchange := NewMockExchange("mock", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(100)})
	oracle := NewPriceOracle([]string{TokenTRON}, []Exchange{exchange}, &PriceFilter{
		MaxAge:           time.Minute,
		OutlierThreshold: 1,
		MinSources:       1,
		MaxPriceChange:   1,
	}, time.Minute)

	ctx := context.Background()
	if err := oracle.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer oracle.Stop()

	// 首次调用查询交易所
	price, err := oracle.GetPrice(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("GetPrice failed on first call: %v", err)
	}
	if price.Price.Cmp(big.NewFloat(100)) != 0 {
		t.Fatalf("expected price 100 on first call, got %s", price.Price.String())
	}

	// 修改交易所价格
	exchange.SetPrice(TokenTRON, big.NewFloat(200))

	// 再次调用，使用缓存（价格不刷新）
	price, err = oracle.GetPrice(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("GetPrice failed on cached read: %v", err)
	}
	if price.Price.Cmp(big.NewFloat(100)) != 0 {
		t.Fatalf("expected price 100 on cached read, got %s", price.Price.String())
	}

	// 强制缓存过期
	oracle.cacheMutex.Lock()
	oracle.priceCache[TokenTRON].Timestamp = time.Now().Add(-time.Hour)
	oracle.cacheMutex.Unlock()

	// 再次调用，价格刷新
	price, err = oracle.GetPrice(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("GetPrice failed after cache expiry: %v", err)
	}
	if price.Price.Cmp(big.NewFloat(200)) != 0 {
		t.Fatalf("expected price 200 after cache expiry, got %s", price.Price.String())
	}
}

func TestPriceOracle_GetPrices(t *testing.T) {
	mock := NewMockExchange("mock", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(42), TokenBNB: big.NewFloat(42)})
	oracle := NewPriceOracle([]string{TokenTRON, TokenBNB}, []Exchange{mock}, &PriceFilter{
		MaxAge:           time.Minute,
		OutlierThreshold: 1,
		MinSources:       1,
		MaxPriceChange:   1,
	}, time.Minute)

	ctx := context.Background()
	result, err := oracle.GetPrices(ctx, []string{TokenTRON, TokenBNB})
	if err != nil {
		t.Fatalf("GetPrices failed: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 prices, got %d", len(result))
	}

	for _, token := range []string{TokenTRON, TokenBNB} {
		data, ok := result[token]
		if !ok {
			t.Fatalf("missing price for token %s", token)
		}
		if data == nil {
			t.Fatalf("nil price data for token %s", token)
		}
		if data.Token != token {
			t.Fatalf("expected token %s, got %s", token, data.Token)
		}
	}
}

func TestPriceOracle_FetchPricesFromExchanges(t *testing.T) {
	healthy := NewMockExchange("healthy", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(10)})
	unhealthy := NewMockExchange("unhealthy", 1, false, map[string]*big.Float{TokenTRON: big.NewFloat(20)})
	oracle := NewPriceOracle([]string{TokenTRON, TokenBNB}, []Exchange{healthy, unhealthy}, &PriceFilter{
		MaxAge:           time.Minute,
		OutlierThreshold: 1,
		MinSources:       1,
		MaxPriceChange:   1,
	}, time.Minute)

	ctx := context.Background()
	points, err := oracle.fetchPricesFromExchanges(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("fetchPricesFromExchanges failed: %v", err)
	}

	if len(points) != 1 {
		t.Fatalf("expected 1 price point, got %d", len(points))
	}

	if points[0].Exchange != healthy.name {
		t.Fatalf("expected exchange %s, got %s", healthy.name, points[0].Exchange)
	}

	if unhealthy.GetPriceCount() != 0 {
		t.Fatalf("unhealthy exchange should not be queried, got %d calls", unhealthy.GetPriceCount())
	}
}

func TestPriceOracle_ApplyFilters(t *testing.T) {
	mock := NewMockExchange("mock", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(1)})
	filter := &PriceFilter{
		MaxAge:           time.Hour,
		OutlierThreshold: 0.1,
		MinSources:       2,
		MaxPriceChange:   1,
	}
	oracle := NewPriceOracle([]string{TokenTRON, TokenBNB}, []Exchange{mock}, filter, time.Minute)

	now := time.Now()
	prices := []PricePoint{
		NewPricePoint("a", "", big.NewFloat(100), 1, now.Add(-30*time.Minute)),
		NewPricePoint("stale", "", big.NewFloat(90), 1, now.Add(-2*time.Hour)),
		NewPricePoint("b", "", big.NewFloat(101), 1, now.Add(-10*time.Minute)),
		NewPricePoint("outlier", "", big.NewFloat(130), 1, now.Add(-5*time.Minute)),
	}

	filtered := oracle.applyFilters(prices)

	if len(filtered) != 2 {
		t.Fatalf("expected 2 filtered points, got %d", len(filtered))
	}

	for _, p := range filtered {
		if p.Exchange == "stale" || p.Exchange == "outlier" {
			t.Fatalf("unexpected price point %s in filtered results", p.Exchange)
		}
	}
}

func TestPriceOracle_AppliesPriceChangeLimit(t *testing.T) {
	mock := NewMockExchange("mock", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(100)})
	filter := &PriceFilter{
		MaxAge:           time.Minute,
		OutlierThreshold: 1,
		MinSources:       1,
		MaxPriceChange:   0.1,
	}
	oracle := NewPriceOracle([]string{TokenTRON, TokenBNB}, []Exchange{mock}, filter, time.Minute)
	ctx := context.Background()

	// 初始价格为100
	price, err := oracle.GetPrice(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("GetPrice failed: %v", err)
	}

	if price.Price.Cmp(big.NewFloat(100)) != 0 {
		t.Fatalf("expected initial price 100, got %s", price.Price.String())
	}

	// 强制缓存过期
	oracle.cacheMutex.Lock()
	oracle.priceCache[TokenTRON].Timestamp = time.Now().Add(-time.Hour)
	oracle.cacheMutex.Unlock()

	// 调整价格为200，阻尼限制（上升）价格为110
	mock.SetPrice(TokenTRON, big.NewFloat(200))
	price, err = oracle.GetPrice(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("GetPrice failed after cache expiry: %v", err)
	}
	expected := big.NewFloat(110)
	if price.Price.Cmp(expected) != 0 {
		t.Fatalf("expected damped price %s, got %s", expected.String(), price.Price.String())
	}
	if mock.GetPriceCount() != 2 {
		t.Fatalf("expected exchange to be queried twice, got %d", mock.GetPriceCount())
	}

	// 强制缓存过期
	oracle.cacheMutex.Lock()
	oracle.priceCache[TokenTRON].Timestamp = time.Now().Add(-time.Hour)
	oracle.cacheMutex.Unlock()

	// 调整价格为50，阻尼限制（下降）价格为
	mock.SetPrice(TokenTRON, big.NewFloat(50))
	price, err = oracle.GetPrice(ctx, TokenTRON)
	if err != nil {
		t.Fatalf("GetPrice failed after second cache expiry: %v", err)
	}
	expected = big.NewFloat(99)
	if price.Price.Cmp(expected) != 0 {
		t.Fatalf("expected damped price %s, got %s", expected.String(), price.Price.String())
	}
	if mock.GetPriceCount() != 3 {
		t.Fatalf("expected exchange to be queried three times, got %d", mock.GetPriceCount())
	}
}

func TestPriceOracle_CalculateWeightedMedian(t *testing.T) {
	oracle := NewPriceOracle([]string{TokenTRON, TokenBNB}, nil, DefaultFilter(), time.Minute)
	prices := []PricePoint{
		NewPricePoint("a", "", big.NewFloat(100), 1, time.Now()),
		NewPricePoint("b", "", big.NewFloat(200), 2, time.Now()),
		NewPricePoint("c", "", big.NewFloat(300), 1, time.Now()),
	}

	median := oracle.calculateWeightedMedian(prices)
	expected := big.NewFloat(200)
	if median.Cmp(expected) != 0 {
		t.Fatalf("expected median %s, got %s", expected.String(), median.String())
	}
}

func TestPriceOracle_CalculateConfidence(t *testing.T) {
	exchanges := []Exchange{
		NewMockExchange("a", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(100)}),
		NewMockExchange("b", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(100)}),
		NewMockExchange("c", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(100)}),
		NewMockExchange("d", 1, true, map[string]*big.Float{TokenTRON: big.NewFloat(100)}),
	}
	oracle := NewPriceOracle([]string{TokenTRON, TokenBNB}, exchanges, DefaultFilter(), time.Minute)

	prices := []PricePoint{
		NewPricePoint("a", TokenTRON, big.NewFloat(100), 1, time.Now()),
		NewPricePoint("b", TokenTRON, big.NewFloat(100), 1, time.Now()),
	}
	confidence := oracle.calculateConfidence(prices)
	expected := 0.75
	if math.Abs(confidence-expected) > 1e-6 {
		t.Fatalf("expected confidence %.2f, got %.6f", expected, confidence)
	}

	lowConfidence := oracle.calculateConfidence([]PricePoint{{}})
	if math.Abs(lowConfidence-0.5) > 1e-6 {
		t.Fatalf("expected fallback confidence 0.5, got %.6f", lowConfidence)
	}
}
