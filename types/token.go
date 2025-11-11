package types

import "math/big"

type TokenType string

const (
	TokenBNB  TokenType = "BNB"
	TokenTRON TokenType = "TRX"
	TokenMEC  TokenType = "MEC"
)

// 代币精度
var TokenDecimals = map[TokenType]int64{
	TokenBNB:  18,
	TokenTRON: 6,
	TokenMEC:  8,
}

func GetBaseAmount(token TokenType, amount *big.Float) *big.Int {
	decimalMul := new(big.Float).SetInt(new(big.Int).Exp(
		big.NewInt(10),
		big.NewInt(TokenDecimals[token]),
		nil,
	))
	baseAmount, _ := new(big.Float).Mul(amount, decimalMul).Int(nil)
	return baseAmount
}

// DefaultTokens 返回默认支持的代币列表
func DefaultTokens() []TokenType {
	return []TokenType{TokenTRON, TokenBNB, TokenMEC}
}
