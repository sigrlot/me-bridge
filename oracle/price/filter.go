package price

import "time"

// PriceFilter 价格过滤器配置
type PriceFilter struct {
	MaxAge           time.Duration `json:"max_age"`           // 最大数据年龄（12小时）
	OutlierThreshold float64       `json:"outlier_threshold"` // 异常值阈值
	MinSources       int           `json:"min_sources"`       // 最少数据源数量
	MaxPriceChange   float64       `json:"max_price_change"`  // 最大价格变化幅度，为0则不使用
}

func NewPriceFilter(maxAge time.Duration, outlierThreshold float64, minSources int, maxPriceChange float64) *PriceFilter {
	return &PriceFilter{
		MaxAge:           maxAge,
		OutlierThreshold: outlierThreshold,
		MinSources:       minSources,
		MaxPriceChange:   maxPriceChange,
	}
}

func DefaultFilter() *PriceFilter {
	return &PriceFilter{
		MaxAge:           12 * time.Hour, // 12小时数据有效期
		OutlierThreshold: 0.1,            // 10%异常值阈值
		MinSources:       2,              // 至少2个数据源
		MaxPriceChange:   0.2,            // 最大20%价格变化
	}
}
