package relayer

import (
	"fmt"
	"math/big"

	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/oracle/price"
)

// FeeCalculator 计算跨链交易的费用
type FeeCalculator interface {
	CalculateFee(token common.TokenType, amount *big.Float) (*big.Float, error)
}

// ComplexFeeCalculator 复合费用计算器
type ComplexFeeCalculator struct {
	priceOracle   price.Oracle
	fixedFee      *big.Float // 固定费用(USD)
	percentagePay *big.Float // 费用百分比，例如0.01表示1%
	minFee        *big.Float // 最小费用
	maxFee        *big.Float // 最大费用
}

// NewComplexFeeCalculator 创建一个复合费用计算器
func NewComplexFeeCalculator(priceOracle price.Oracle, fixedFee, percentage, minFee, maxFee *big.Float) *ComplexFeeCalculator {
	return &ComplexFeeCalculator{
		priceOracle:   priceOracle,
		fixedFee:      fixedFee,
		percentagePay: percentage,
		minFee:        minFee,
		maxFee:        maxFee,
	}
}

// CalculateFee 根据金额计算费用
func (c *ComplexFeeCalculator) CalculateFee(token common.TokenType, amount *big.Float) (*big.Float, error) {
	value, err := c.priceOracle.EstimateValue(token, amount)
	if err != nil {
		return nil, fmt.Errorf("failed to estimate value for fee calculation: %w", err)
	}

	// 计算百分比费用
	// TODO: 确定具体收费需求
	percentageFee := new(big.Float).Mul(value, c.percentagePay)

	// 计算总费用
	fee := new(big.Float).Add(percentageFee, c.fixedFee)

	// 应用最小费用限制
	if c.minFee != nil && c.minFee.Cmp(big.NewFloat(0)) > 0 && fee.Cmp(c.minFee) < 0 {
		fee.Set(c.minFee)
	}

	// 应用最大费用限制
	if c.maxFee != nil && c.maxFee.Cmp(big.NewFloat(0)) > 0 && fee.Cmp(c.maxFee) > 0 {
		fee.Set(c.maxFee)
	}

	return fee, nil
}
