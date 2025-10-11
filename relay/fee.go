package relay

import (
	"context"
	"math/big"

	"github.com/st-chain/me-bridge/oracle/price"
)

// FeeCalculator 计算跨链交易的费用
type FeeCalculator interface {
	CalculateFee(token string, value *big.Int, fee *big.Int) (*big.Int, error)
}

// GasFeeCalculator 计算交易上链的gas费用
type GasFeeCalculator struct {
	priceOracle *price.PriceOracle
}

func NewFixedFeeCalculator(priceOracle *price.PriceOracle) *GasFeeCalculator {
	return &GasFeeCalculator{priceOracle: priceOracle}
}

// CalculateFee 返回固定费用
func (f *GasFeeCalculator) CalculateFee(token string, value *big.Int, fee *big.Int) (*big.Int, error) {
	ctx := context.Background()
	price, err := f.priceOracle.GetPrice(ctx, token)
	if err != nil {
		return nil, err
	}

	// usdtFee = fee / 精度 * price.Price / 批量数量（100）
	usdtFee := new(big.Float).Quo(new(big.Float).SetInt(fee), big.NewFloat(1e8))
	usdtFee = new(big.Float).Mul(usdtFee, price.Price)
	usdtFee = new(big.Float).Quo(usdtFee, big.NewFloat(100))

	return usdtFee.Int(nil), nil
}
	usdtFee := new(big.Float).Quo(new(big.Float).SetInt(fee), big.NewFloat(1e8))

	// 根据

	return feeInt, nil
}

// PercentageFeeCalculator 百分比费用计算器
type PercentageFeeCalculator struct {
	percentage float64 // 费用百分比，例如0.01表示1%
	minFee     *big.Int
	maxFee     *big.Int
}

// NewPercentageFeeCalculator 创建一个百分比费用计算器
func NewPercentageFeeCalculator(percentage float64, minFee, maxFee *big.Int) *PercentageFeeCalculator {
	return &PercentageFeeCalculator{
		percentage: percentage,
		minFee:     minFee,
		maxFee:     maxFee,
	}
}

// CalculateFee 根据交易金额计算费用
func (p *PercentageFeeCalculator) CalculateFee(value *big.Int) (*big.Int, error) {
	fee := new(big.Float).Mul(new(big.Float).SetInt(value), big.NewFloat(p.percentage))
	feeInt, _ := fee.Int(nil)

	// 应用最小费用限制
	if p.minFee != nil && feeInt.Cmp(p.minFee) < 0 {
		feeInt.Set(p.minFee)
	}

	// 应用最大费用限制
	if p.maxFee != nil && feeInt.Cmp(p.maxFee) > 0 {
		feeInt.Set(p.maxFee)
	}

	return feeInt, nil
}

// ChainFeeCalculator 复合费用计算器，结合固定费用和百分比费用
type ChainFeeCalculator struct {
	fixed      *GasFeeCalculator
	percentage *PercentageFeeCalculator
}

// NewCompositeFeeCalculator 创建一个复合费用计算器
func NewCompositeFeeCalculator(fixed *GasFeeCalculator, percentage *PercentageFeeCalculator) *ChainFeeCalculator {
	return &ChainFeeCalculator{
		fixed:      fixed,
		percentage: percentage,
	}
}

// CalculateFee 计算总费用
func (c *ChainFeeCalculator) CalculateFee(value *big.Int) (*big.Int, error) {
	fixedFee, err := c.fixed.CalculateFee(value)
	if err != nil {
		return nil, err
	}

	percentageFee, err := c.percentage.CalculateFee(value)
	if err != nil {
		return nil, err
	}

	totalFee := new(big.Int).Add(fixedFee, percentageFee)
	return totalFee, nil
}
