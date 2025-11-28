package price

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/log"
)

// rootOracle 全局价格预言机实例
var (
	rootOracle Oracle
	once       sync.Once
)

func GetRootOracle() (Oracle, error) {
	if rootOracle == nil {
		return nil, fmt.Errorf("root price oracle is nil")
	}
	return rootOracle, nil
}

func SetRootOracle(oracle Oracle) {
	once.Do(func() {
		rootOracle = oracle
	})
}

// Oracle 价格估值接口，用于解耦和测试
type Oracle interface {
	// GetPrice 获取指定token的最新价格
	GetPrice(ctx context.Context, token common.TokenType) (*PriceData, error)

	// GetPrices 批量获取指定token的最新价格
	GetPrices(ctx context.Context, tokens []common.TokenType) (map[common.TokenType]*PriceData, error)

	// EstimateValue 计算指定数量token的总价值（以USD计价）
	EstimateValue(token common.TokenType, amount *big.Float) (*big.Float, error)

	// Start 启动价格预言机服务
	Start() error

	// Stop 停止价格预言机服务
	Stop() error
}

// PriceOracle 价格预言机
type PriceOracle struct {
	ctx    context.Context
	cancel context.CancelFunc

	tokens    []common.TokenType
	exchanges []Exchange
	filter    *Filter

	// 价格缓存
	priceCache map[common.TokenType]*PriceData
	priceAge   time.Duration // 缓存有效期，为0时不限制有效期
	priceMutex sync.RWMutex

	updateTicker   *time.Ticker
	updateInterval time.Duration
	updateDamping  float64 // 最大价格变化幅度，为0则不使用价格变化限制

	logger *log.Logger
}

// NewPriceOracle 创建新的价格预言机实例
func NewPriceOracle(
	tokens []common.TokenType,
	exchanges []Exchange,
	initPrice map[common.TokenType]*PriceData,
	filter *Filter,
	priceAge time.Duration,
	updateInterval time.Duration,
	updateDamping float64,
) *PriceOracle {
	ctx, cancel := context.WithCancel(context.Background())

	// 设置时间默认值
	if updateInterval == 0 {
		updateInterval = 60 * time.Minute
	}
	if priceAge == 0 {
		priceAge = 12 * time.Hour
	}

	return &PriceOracle{
		ctx:    ctx,
		cancel: cancel,

		tokens:    tokens,
		exchanges: exchanges,
		filter:    filter,

		priceCache:     initPrice,
		priceAge:       priceAge,
		updateInterval: updateInterval,
		updateDamping:  updateDamping,
		logger:         log.WithComponent("price-oracle"),
	}
}

// Start 启动价格更新服务
func (o *PriceOracle) Start() error {
	o.logger.Info("start price oracle service")
	o.ctx, o.cancel = context.WithTimeout(context.Background(), 30*time.Second)

	// 立即获取一次价格
	var wg sync.WaitGroup
	ok := true
	for _, token := range o.tokens {
		wg.Add(1)
		go func(t common.TokenType) {
			defer wg.Done()
			if _, err := o.updatePrice(o.ctx, t); err != nil {
				o.logger.Error("init price failed", map[string]any{
					"token": t,
					"error": err.Error(),
				})
				ok = false
			}
		}(token)
	}
	wg.Wait()

	// 检查所有代币价格是否都初始化成功
	if !ok {
		return fmt.Errorf("failed to initialize prices for all tokens")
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
func (o *PriceOracle) GetPrice(ctx context.Context, token common.TokenType) (*PriceData, error) {
	// 先检查缓存
	o.priceMutex.RLock()
	cached := o.priceCache[token]
	o.priceMutex.RUnlock()

	// 如果缓存有效，直接返回
	if cached != nil && (o.priceAge == 0 || time.Since(cached.Timestamp) < o.priceAge) {
		return cached, nil
	}

	// 缓存过期或不存在，重新获取
	return o.updatePrice(ctx, token)
}

// GetPrices 批量获取价格
func (o *PriceOracle) GetPrices(ctx context.Context, tokens []common.TokenType) (map[common.TokenType]*PriceData, error) {
	result := make(map[common.TokenType]*PriceData)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, token := range tokens {
		wg.Add(1)
		go func(t common.TokenType) {
			defer wg.Done()

			price, err := o.GetPrice(ctx, t)
			if err != nil {
				o.logger.Error("get price failed", map[string]any{
					"token": t,
					"error": err.Error(),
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
				go func(t common.TokenType) {
					if _, err := o.updatePrice(o.ctx, t); err != nil {
						o.logger.Error("periodic price update failed", map[string]any{
							"token": t,
							"error": err.Error(),
						})
					}
				}(token)
			}
		}
	}
}

// updatePrice 更新单个代币价格
func (o *PriceOracle) updatePrice(ctx context.Context, token common.TokenType) (*PriceData, error) {
	// 从所有交易所获取价格
	pricePoints, err := o.fetchPricesFromExchanges(ctx, token)
	if err != nil {
		o.priceMutex.RLock()
		cached := o.priceCache[token]
		o.priceMutex.RUnlock()

		// 如果缓存有效，直接返回
		if cached != nil && (o.priceAge == 0 || time.Since(cached.Timestamp) < o.priceAge) {
			o.logger.Info("Update price useing the cache", map[string]any{
				"token": token,
				"price": fmt.Sprintf("%v", cached.Price),
				"error": err.Error(),
			})
			return cached, nil
		}

		return nil, fmt.Errorf("failed to fetch prices from exchanges for token %s: %w", token, err)
	}

	// 应用过滤器
	filteredPrices, err := o.filter.Filter(pricePoints)
	if err != nil {
		return nil, fmt.Errorf("failed to filter prices for token %s: %w", token, err)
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
		ValidUntil:     time.Now().Add(o.priceAge),
	}

	// 更新缓存
	o.priceMutex.Lock()
	o.priceCache[token] = priceData
	o.priceMutex.Unlock()

	o.logger.Info("price update success", map[string]any{
		"token":      token,
		"price":      finalPrice.String(),
		"confidence": confidence,
		"sources":    len(filteredPrices),
	})

	return priceData, nil
}

// fetchPricesFromExchanges 从所有交易所获取价格
func (o *PriceOracle) fetchPricesFromExchanges(ctx context.Context, token common.TokenType) ([]PricePoint, error) {
	var prices []PricePoint
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, exchange := range o.exchanges {
		wg.Add(1)
		go func(ex Exchange) {
			defer wg.Done()

			// 检查交易所健康状态
			if !ex.IsHealthy(ctx) {
				o.logger.Warn("skipping unhealthy exchange for token", map[string]any{
					"exchange": ex.Name(),
					"token":    token,
				})
				return
			}

			// 从交易所获取价格
			point, err := ex.GetPrice(ctx, token)
			if err != nil {
				o.logger.Info("failed to get exchange price", map[string]any{
					"exchange": ex.Name(),
					"token":    token,
					"error":    err.Error(),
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

// calculateWeightedMedian 计算加权中位数
func (o *PriceOracle) calculateWeightedMedian(prices []PricePoint) *big.Float {
	if len(prices) == 0 {
		return big.NewFloat(0)
	}

	if len(prices) == 1 {
		return prices[0].Price
	}

	// 按价格排序
	sortedPrices := make(PricePoints, len(prices))
	copy(sortedPrices, prices)
	sort.Sort(sortedPrices)

	// 计算累积权重
	totalWeight := 0.0
	for _, price := range sortedPrices {
		totalWeight += price.Weight
	}

	// 如果总权重为0，将所有权重设置1
	if totalWeight == 0 {
		for i := range sortedPrices {
			sortedPrices[i].Weight = 1.0
		}
		totalWeight = float64(len(sortedPrices))
	}

	halfWeight := totalWeight / 2
	cumulativeWeight := 0.0

	for i, price := range sortedPrices {
		cumulativeWeight += price.Weight

		if cumulativeWeight >= halfWeight {
			if i == 0 || cumulativeWeight-price.Weight < halfWeight {
				return price.Price
			}

			// 线性插值
			prevPrice := sortedPrices[i-1].Price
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
	return sortedPrices[len(sortedPrices)-1].Price
}

// applyPriceChangeLimit 应用价格波动阻尼限制
func (o *PriceOracle) applyPriceChangeLimit(token common.TokenType, newPrice *big.Float) *big.Float {
	if o.updateDamping == 0 {
		return newPrice
	}

	o.priceMutex.RLock()
	cached := o.priceCache[token]
	o.priceMutex.RUnlock()

	if cached == nil {
		return newPrice // 没有历史价格，直接返回新价格
	}

	oldPrice := cached.Price

	// 计算价格变化率
	diff := new(big.Float).Sub(newPrice, oldPrice)
	diff.Abs(diff)
	changeRate := new(big.Float).Quo(diff, oldPrice)

	maxChange := big.NewFloat(o.updateDamping)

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

// EstimateValue 计算指定数量token的总价值
func (o *PriceOracle) EstimateValue(token common.TokenType, amount *big.Float) (*big.Float, error) {
	price, err := o.GetPrice(o.ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to get price for token %s: %w", token, err)
	}

	// 计算估值：amount * price
	value := new(big.Float).Mul(amount, price.Price)
	return value, nil
}

func DefaultPriceOracle() *PriceOracle {
	return NewPriceOracle(common.DefaultTokens(), DefaultExchanges(), make(map[common.TokenType]*PriceData), DefaultFilter(), 12*time.Hour, 5*time.Minute, 0.2)
}
