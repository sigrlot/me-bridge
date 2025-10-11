package price

import (
	"fmt"
	"math/big"
	"sort"

	"github.com/st-chain/me-bridge/log"
)

// PriceFilter 价格过滤器配置
type PriceFilter struct {
	outlierThreshold float64 // 离散性筛选阈值（相对于中位数），可用数据源必须大于3个才会生效，为0则不进行过滤
	minSources       int     // 过滤后可用的最少数据源数量，低于该值会报错，为0则不进行检查

	logger *log.Logger
}

func NewPriceFilter(outlierThreshold float64, minSources int) *PriceFilter {
	return &PriceFilter{
		outlierThreshold: outlierThreshold,
		minSources:       minSources,
		logger:           log.WithComponent("price-filter"),
	}
}

// Filter 应用数据过滤器
func (f *PriceFilter) Filter(prices []PricePoint) ([]PricePoint, error) {
	// 异常值清洗
	filtered := f.removeOutliers(prices)

	// 检查最少数据源数量
	if len(filtered) < f.minSources {
		return nil, fmt.Errorf("insufficient price sources after filtering: got %d, need %d",
			len(filtered), f.minSources)
	}

	return filtered, nil
}

// removeOutliers 进行离散性筛选并移除异常数据
func (f *PriceFilter) removeOutliers(prices []PricePoint) []PricePoint {
	count := len(prices)
	if f.outlierThreshold == 0 || (count < f.minSources || count < 3) {
		return prices // 不检查或可用数据太少
	}

	// 计算中位数
	median := f.calculateMedian(prices)

	// 过滤异常值
	var filtered []PricePoint
	threshold := big.NewFloat(f.outlierThreshold)

	for _, price := range prices {
		// 计算与中位数的相对差异
		diff := new(big.Float).Sub(price.Price, median)
		diff.Abs(diff)
		ratio := new(big.Float).Quo(diff, median)

		if ratio.Cmp(threshold) <= 0 {
			filtered = append(filtered, price)
		} else {
			f.logger.Warn("remove outliers price", map[string]any{
				"exchange": price.Exchange,
				"price":    price.Price.String(),
				"median":   median.String(),
				"ratio":    ratio.String(),
			})
		}
	}

	return filtered
}

// calculateMedian 计算价格中位数
func (f *PriceFilter) calculateMedian(prices []PricePoint) *big.Float {
	// 使用 PricePoints 类型进行排序
	sortedPrices := make(PricePoints, len(prices))
	copy(sortedPrices, prices)
	sort.Sort(sortedPrices)

	mid := len(sortedPrices) / 2
	if len(sortedPrices)%2 == 0 {
		// 偶数个，取平均值
		sum := new(big.Float).Add(sortedPrices[mid-1].Price, sortedPrices[mid].Price)
		return new(big.Float).Quo(sum, big.NewFloat(2))
	} else {
		// 奇数个，取中间值
		return sortedPrices[mid].Price
	}
}

func DefaultFilter() *PriceFilter {
	return NewPriceFilter(0.1, 2)
}
