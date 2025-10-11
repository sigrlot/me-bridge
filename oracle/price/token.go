package price

import (
	"fmt"
	"math/big"
)

const (
	TokenTRON string = "TRX"
	TokenBNB  string = "BNB"
)

// 代币精度
var TokenDecimals = map[string]int{
	TokenTRON: 6,
	TokenBNB:  8,
}

func GetTokenDecimal(token string) (int, error) {
	if decimal, ok := TokenDecimals[token]; ok {
		return decimal, nil
	}
	return 0, fmt.Errorf("unsupported token: %s", token)
}

func GetUSDTValue(token string, amount *big.Float) *big.Float {
	decimals, ok := TokenDecimals[token]
	if !ok {
		decimals = 18 // 默认精度
	}
	precision := new(big.Float).SetFloat64(float64(1))
	precision.Quo(precision, new(big.Float).SetFloat64(float64Pow(10, decimals)))
	return new(big.Float).Mul(amount, precision)
}

func DefaultTokens() []string {
	return []string{TokenTRON, TokenBNB}
}
