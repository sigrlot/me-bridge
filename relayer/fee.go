package relayer

import (
	"math/big"

	"github.com/st-chain/me-bridge/oracle/price"
)

// FeeCalculator 计算跨链交易的费用
type FeeCalculator interface {
	CalculateFee(token string, amount *big.Float, gasFee *big.Float) (*big.Float, error)
}

// BatchFeeCalculator 计算批量交易的分摊gas费用
type BatchFeeCalculator struct {
	priceOracle *price.PriceOracle
}

func NewBatchFeeCalculator(priceOracle *price.PriceOracle) *BatchFeeCalculator {
	return &BatchFeeCalculator{priceOracle: priceOracle}
}

func (c *BatchFeeCalculator) CalculateFee(token string, amount *big.Float, gasFee *big.Float) (*big.Float, error) {
	value, err := c.priceOracle.EstimateValue(token, gasFee)
	if err != nil {
		return nil, err
	}

	// 批量交易费用，目前设定为交易金额的0.5%
	fee := new(big.Float).Quo(value, big.NewFloat(200))
	return fee, nil
}

// PercentageFeeCalculator 百分比费用计算器
type PercentageFeeCalculator struct {
	percentage float64 // 费用百分比，例如0.01表示1%
	minFee     *big.Float
	maxFee     *big.Float
}

// NewPercentageFeeCalculator 创建一个百分比费用计算器
func NewPercentageFeeCalculator(percentage float64, minFee, maxFee *big.Float) *PercentageFeeCalculator {
	return &PercentageFeeCalculator{
		percentage: percentage,
		minFee:     minFee,
		maxFee:     maxFee,
	}
}

// CalculateFee 根据交易金额计算费用
func (c *PercentageFeeCalculator) CalculateFee(token string, amount *big.Float, gasFee *big.Float) (*big.Float, error) {
	fee := new(big.Float).Mul(amount, big.NewFloat(c.percentage))

	// 应用最小费用限制
	if c.minFee != nil && fee.Cmp(c.minFee) < 0 {
		fee.Set(c.minFee)
	}

	// 应用最大费用限制
	if c.maxFee != nil && fee.Cmp(c.maxFee) > 0 {
		fee.Set(c.maxFee)
	}

	return fee, nil
}

// CompositeFeeCalculator 复合费用计算器，结合批量交易费用和百分比费用
type CompositeFeeCalculator struct {
	batch      *BatchFeeCalculator
	percentage *PercentageFeeCalculator
}

func NewCompositeFeeCalculator(batch *BatchFeeCalculator, percentage *PercentageFeeCalculator) *CompositeFeeCalculator {
	return &CompositeFeeCalculator{
		batch:      batch,
		percentage: percentage,
	}
}

func (c *CompositeFeeCalculator) CalculateFee(token string, amount *big.Float, gasFee *big.Float) (*big.Float, error) {
	batchFee, err := c.batch.CalculateFee(token, amount, gasFee)
	if err != nil {
		return nil, err
	}

	percentageFee, err := c.percentage.CalculateFee(token, amount, gasFee)
	if err != nil {
		return nil, err
	}

	totalFee := new(big.Float).Add(batchFee, percentageFee)
	return totalFee, nil
}
