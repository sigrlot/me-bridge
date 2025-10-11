package price

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
)

// PriceOracle 价格预言机
type PriceOracle struct {
	ctx    context.Context
	cancel context.CancelFunc

	tokens    []string
	exchanges []Exchange
	filter    *PriceFilter

	// 价格缓存
	priceCache     map[string]*PriceData
	cacheAge       time.Duration // 缓存有效期，为0时不限制有效期
	cacheMutex     sync.RWMutex
	updateTicker   *time.Ticker
	updateInterval time.Duration

	logger *log.Logger
}

// NewPriceOracle 创建新的价格预言机实例
func NewPriceOracle(tokens []string, exchanges []Exchange, filter *PriceFilter, cacheAge time.Duration, updateInterval time.Duration) *PriceOracle {
	ctx, cancel := context.WithCancel(context.Background())

	return &PriceOracle{
		ctx:    ctx,
		cancel: cancel,

		tokens:    tokens,
		exchanges: exchanges,
		filter:    filter,

		priceCache:     make(map[string]*PriceData),
		cacheAge:       cacheAge,
		updateInterval: updateInterval,
		logger:         log.WithComponent("price-oracle"),
	}
}

// Start 启动价格更新服务
func (o *PriceOracle) Start(ctx context.Context) error {
	o.logger.Info("start price oracle service")

	// 立即获取一次价格
	for _, token := range o.tokens {
		go func(t string) {
			if _, err := o.updatePrice(ctx, t); err != nil {
				o.logger.Error("init price failed", map[string]any{
					"token": t,
					"error": err,
				})
			}
		}(token)
	}

	// 启动定期更新
	o.updateTicker = time.NewTicker(o.updateInterval)
	go o.updateLoop()

	return nil
}

// Stop 停止服务
func (o *PriceOracle) Stop() error {
	o.logger.Info("stop price oracle service")

	if o.updateTicker != nil {
		o.updateTicker.Stop()
	}

	o.cancel()
	return nil
}

// GetPrice 获取代币价格
func (o *PriceOracle) GetPrice(ctx context.Context, token string) (*PriceData, error) {
	// 先检查缓存
	o.cacheMutex.RLock()
	cached := o.priceCache[token]
	o.cacheMutex.RUnlock()

	// 如果缓存有效，直接返回
	// cacheValidityPeriod为0时不限制有效期
	if cached != nil && (o.cacheAge == 0 || time.Since(cached.Timestamp) < o.cacheAge) {
		return cached, nil
	}

	// 缓存过期或不存在，重新获取
	return o.updatePrice(ctx, token)
}

// GetPrices 批量获取价格
func (o *PriceOracle) GetPrices(ctx context.Context, tokens []string) (map[string]*PriceData, error) {
	result := make(map[string]*PriceData)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, token := range tokens {
		wg.Add(1)
		go func(t string) {
			defer wg.Done()

			price, err := o.GetPrice(ctx, t)
			if err != nil {
				o.logger.Error("get price failed", map[string]any{
					"token": t,
					"error": err,
				})
				return
			}

			mu.Lock()
			result[t] = price
			mu.Unlock()
		}(token)
	}

	wg.Wait()
	return result, nil
}

// updateLoop 定期更新价格
func (o *PriceOracle) updateLoop() {
	for {
		select {
		case <-o.ctx.Done():
			return
		case <-o.updateTicker.C:
			for _, token := range o.tokens {
				go func(t string) {
					if _, err := o.updatePrice(o.ctx, t); err != nil {
						o.logger.Error("periodic price update failed", map[string]any{
							"token": t,
							"error": err,
						})
					}
				}(token)
			}
		}
	}
}

// updatePrice 更新单个代币价格
func (o *PriceOracle) updatePrice(ctx context.Context, token string) (*PriceData, error) {
	// 从所有交易所获取价格
	pricePoints, err := o.fetchPricesFromExchanges(ctx, token)
	if err != nil {
		return nil, err
	}

	// 应用过滤器
	filteredPrices := o.applyFilters(pricePoints)

	// TODO: 移动到filter中
	if len(filteredPrices) < o.filter.MinSources {
		return nil, fmt.Errorf("insufficient price sources: got %d, need %d",
			len(filteredPrices), o.filter.MinSources)
	}

	// 计算加权中位数
	weightedMedian := o.calculateWeightedMedian(filteredPrices)

	// 应用价格波动限制
	finalPrice := o.applyPriceChangeLimit(token, weightedMedian)

	// 计算置信度
	confidence := o.calculateConfidence(filteredPrices)

	priceData := &PriceData{
		Token:          token,
		Price:          finalPrice,
		WeightedMedian: weightedMedian,
		Confidence:     confidence,
		Sources:        filteredPrices,
		Timestamp:      time.Now(),
		ValidUntil:     time.Now().Add(o.cacheAge),
	}

	// 更新缓存
	o.cacheMutex.Lock()
	o.priceCache[token] = priceData
	o.cacheMutex.Unlock()

	o.logger.Info("price update success", map[string]any{
		"token":      token,
		"price":      finalPrice.String(),
		"confidence": confidence,
		"sources":    len(filteredPrices),
	})

	return priceData, nil
}

// fetchPricesFromExchanges 从所有交易所获取价格
func (o *PriceOracle) fetchPricesFromExchanges(ctx context.Context, token string) ([]PricePoint, error) {
	var prices []PricePoint
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, exchange := range o.exchanges {
		wg.Add(1)
		go func(ex Exchange) {
			defer wg.Done()

			// 检查交易所健康状态
			if !ex.IsHealthy(ctx) {
				o.logger.Warn("exchange unhealthy, skipping", map[string]any{
					"exchange": ex.Name(),
					"token":    token,
				})
				return
			}

			// 从交易所获取价格
			point, err := ex.GetPrice(ctx, token)
			if err != nil {
				o.logger.Error("failed to get exchange price", map[string]any{
					"exchange": ex.Name(),
					"token":    token,
					"error":    err,
				})
				return
			}

			mu.Lock()
			prices = append(prices, *point)
			mu.Unlock()
		}(exchange)
	}

	wg.Wait()

	if len(prices) == 0 {
		return nil, fmt.Errorf("no prices fetched for token %s", token)
	}

	return prices, nil
}

// applyFilters 应用数据过滤器
func (o *PriceOracle) applyFilters(prices []PricePoint) []PricePoint {
	var filtered []PricePoint

	// 1. 数据新鲜度过滤
	// cacheValidityPeriod为0时不限制有效期
	if o.cacheAge > 0 {
		now := time.Now()
		for _, price := range prices {
			if now.Sub(price.Timestamp) <= o.cacheAge {
				filtered = append(filtered, price)
			}
		}
	} else {
		filtered = prices
	}

	// 2. 异常值清洗（数据离散性筛选）
	filtered = o.removeOutliers(filtered)

	return filtered
}

// removeOutliers 移除异常值
func (o *PriceOracle) removeOutliers(prices []PricePoint) []PricePoint {
	if len(prices) < o.filter.MinSources {
		return prices // 数据太少，不进行异常值过滤
	}

	// 计算中位数
	sortedPrices := make([]*big.Float, len(prices))
	for i, price := range prices {
		sortedPrices[i] = price.Price
	}
	sort.Slice(sortedPrices, func(i, j int) bool {
		return sortedPrices[i].Cmp(sortedPrices[j]) < 0
	})

	var median *big.Float
	mid := len(sortedPrices) / 2
	if len(sortedPrices)%2 == 0 {
		// 偶数个，取平均值
		sum := new(big.Float).Add(sortedPrices[mid-1], sortedPrices[mid])
		median = new(big.Float).Quo(sum, big.NewFloat(2))
	} else {
		// 奇数个，取中间值
		median = sortedPrices[mid]
	}

	// 过滤异常值
	threshold := big.NewFloat(o.filter.OutlierThreshold)

	var filtered []PricePoint
	for _, price := range prices {
		// 计算与中位数的相对差异
		diff := new(big.Float).Sub(price.Price, median)
		diff.Abs(diff)
		ratio := new(big.Float).Quo(diff, median)

		if ratio.Cmp(threshold) <= 0 {
			filtered = append(filtered, price)
		} else {
			o.logger.Warn("remove outliers price", map[string]any{
				"exchange": price.Exchange,
				"price":    price.Price.String(),
				"median":   median.String(),
				"ratio":    ratio.String(),
			})
		}
	}

	return filtered
}

// calculateWeightedMedian 计算加权中位数
func (o *PriceOracle) calculateWeightedMedian(prices []PricePoint) *big.Float {
	if len(prices) == 0 {
		return big.NewFloat(0)
	}

	if len(prices) == 1 {
		return prices[0].Price
	}

	// 按价格排序
	sort.Slice(prices, func(i, j int) bool {
		return prices[i].Price.Cmp(prices[j].Price) < 0
	})

	// 计算累积权重
	totalWeight := 0.0
	for _, price := range prices {
		totalWeight += price.Weight
	}

	halfWeight := totalWeight / 2
	cumulativeWeight := 0.0

	for i, price := range prices {
		cumulativeWeight += price.Weight

		if cumulativeWeight >= halfWeight {
			if i == 0 || cumulativeWeight-price.Weight < halfWeight {
				return price.Price
			}

			// 线性插值
			prevPrice := prices[i-1].Price
			currentPrice := price.Price

			weightDiff := cumulativeWeight - halfWeight
			totalSegmentWeight := price.Weight
			ratio := 1.0 - (weightDiff / totalSegmentWeight)

			diff := new(big.Float).Sub(currentPrice, prevPrice)
			diff.Mul(diff, big.NewFloat(ratio))
			result := new(big.Float).Add(prevPrice, diff)

			return result
		}
	}

	// 后备方案：返回最后一个价格
	return prices[len(prices)-1].Price
}

// applyPriceChangeLimit 应用价格波动阻尼限制
func (o *PriceOracle) applyPriceChangeLimit(token string, newPrice *big.Float) *big.Float {
	if o.filter.MaxPriceChange == 0 {
		return newPrice
	}

	o.cacheMutex.RLock()
	cached := o.priceCache[token]
	o.cacheMutex.RUnlock()

	if cached == nil {
		return newPrice // 没有历史价格，直接返回新价格
	}

	oldPrice := cached.Price

	// 计算价格变化率
	diff := new(big.Float).Sub(newPrice, oldPrice)
	diff.Abs(diff)
	changeRate := new(big.Float).Quo(diff, oldPrice)

	maxChange := big.NewFloat(o.filter.MaxPriceChange)

	if changeRate.Cmp(maxChange) > 0 {
		o.logger.Warn("price change exceeds limit, applying damping", map[string]any{
			"token":       token,
			"old_price":   oldPrice.String(),
			"new_price":   newPrice.String(),
			"change_rate": changeRate.String(),
			"max_change":  maxChange.String(),
		})

		// 应用阻尼：限制最大变化幅度
		direction := new(big.Float).Sub(newPrice, oldPrice)
		if direction.Sign() > 0 {
			// 价格上涨
			maxIncrease := new(big.Float).Mul(oldPrice, maxChange)
			return new(big.Float).Add(oldPrice, maxIncrease)
		} else {
			// 价格下跌
			maxDecrease := new(big.Float).Mul(oldPrice, maxChange)
			return new(big.Float).Sub(oldPrice, maxDecrease)
		}
	}

	return newPrice
}

// calculateConfidence 计算置信度
func (o *PriceOracle) calculateConfidence(prices []PricePoint) float64 {
	if len(prices) <= 1 {
		return 0.5 // 低置信度
	}

	// 基于数据源数量的置信度
	sourceConfidence := float64(len(prices)) / float64(len(o.exchanges))
	if sourceConfidence > 1.0 {
		sourceConfidence = 1.0
	}

	// 基于价格一致性的置信度
	if len(prices) < 2 {
		return sourceConfidence * 0.6
	}

	// 计算价格方差
	var sum, sumSquares *big.Float = big.NewFloat(0), big.NewFloat(0)
	count := big.NewFloat(float64(len(prices)))

	for _, price := range prices {
		sum.Add(sum, price.Price)
		square := new(big.Float).Mul(price.Price, price.Price)
		sumSquares.Add(sumSquares, square)
	}

	mean := new(big.Float).Quo(sum, count)
	meanSquare := new(big.Float).Quo(sumSquares, count)
	variance := new(big.Float).Sub(meanSquare, new(big.Float).Mul(mean, mean))

	// 计算变异系数（标准差/均值）
	stdDev := new(big.Float).Sqrt(variance)
	cv := new(big.Float).Quo(stdDev, mean)

	// 变异系数越小，置信度越高
	cvFloat, _ := cv.Float64()
	consistencyConfidence := 1.0 - cvFloat*10 // 简单的转换公式
	if consistencyConfidence < 0 {
		consistencyConfidence = 0
	}
	if consistencyConfidence > 1 {
		consistencyConfidence = 1
	}

	// 综合置信度
	finalConfidence := (sourceConfidence + consistencyConfidence) / 2

	return finalConfidence
}

func DefaultPriceOracle() *PriceOracle {
	return NewPriceOracle(DefaultTokens(), DefaultExchanges(), DefaultFilter(), 12*time.Hour, 5*time.Minute)
}
