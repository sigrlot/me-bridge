package price

import (
	"math/big"
	"time"

	"github.com/st-chain/me-bridge/common"
)

// PriceData 聚合价格数据
type PriceData struct {
	Token          common.TokenType `json:"token"`
	Price          *big.Float       `json:"price"`           // 最终价格
	WeightedMedian *big.Float       `json:"weighted_median"` // 加权中位数
	Confidence     float64          `json:"confidence"`      // 置信度
	Sources        []PricePoint     `json:"sources"`         // 数据源
	Timestamp      time.Time        `json:"timestamp"`       // 最后更新时间
	ValidUntil     time.Time        `json:"valid_until"`     // 有效期
}

func NewPriceData(token common.TokenType, price *big.Float, weightedMedian *big.Float, confidence float64, sources []PricePoint, validDuration time.Duration) *PriceData {
	now := time.Now()
	return &PriceData{
		Token:          token,
		Price:          price,
		WeightedMedian: weightedMedian,
		Confidence:     confidence,
		Sources:        sources,
		Timestamp:      now,
		ValidUntil:     now.Add(validDuration),
	}
}

// PricePoint 表示单个价格数据点
type PricePoint struct {
	Exchange  string           `json:"exchange"`
	Token     common.TokenType `json:"token"`
	Price     *big.Float       `json:"price"`     // 价格（USDT）
	Weight    float64          `json:"weight"`    // 权重（基于交易量等因素）
	Timestamp time.Time        `json:"timestamp"` // 获取时间
}

func NewPricePoint(exchange string, token common.TokenType, price *big.Float, weight float64, timestamp time.Time) PricePoint {
	return PricePoint{
		Exchange:  exchange,
		Token:     token,
		Price:     price,
		Weight:    weight,
		Timestamp: timestamp,
	}
}

// PricePoints 价格点切片类型，实现 sort.Interface
type PricePoints []PricePoint

func (p PricePoints) Len() int {
	return len(p)
}

func (p PricePoints) Less(i, j int) bool {
	return p[i].Price.Cmp(p[j].Price) < 0
}

func (p PricePoints) Swap(i, j int) {
	p[i], p[j] = p[j], p[i]
}
