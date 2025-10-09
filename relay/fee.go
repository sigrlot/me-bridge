package relay

import "math/big"

// FeeCalculator 计算跨链交易的费用
type FeeCalculator interface {
	CalculateFee(value *big.Int) (*big.Int, error)
}
