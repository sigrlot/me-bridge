package common

import "math/big"

type TokenType string

const (
	TokenBNB  TokenType = "BNB"
	TokenTRON TokenType = "TRX"
	TokenMEC  TokenType = "MEC"

	// ERC20 代币
	TokenUSDT TokenType = "USDT"
	TokenUSDC TokenType = "USDC"
)

// 代币精度
var TokenDecimals = map[TokenType]int64{
	// 原生代币精度
	TokenBNB:  18,
	TokenTRON: 6,
	TokenMEC:  8,
	// ERC20 代币精度
	TokenUSDT: 6,
	TokenUSDC: 6,
}

// 网络的代币类型
var NetTokens = map[string]TokenType{
	"bsc":  TokenBNB,
	"tron": TokenTRON,
	"meta": TokenMEC,
}

var ERC20Tokens = map[string]TokenType{
	"usdt": TokenUSDT,
	"usdc": TokenUSDC,
}

// GetNetToken 返回指定网络对应的代币类型
func GetNetToken(network string) TokenType {

	return NetTokens[network]
}

// GetERC20Token 返回指定 ERC20 代币类型
func GetERC20Token(token string) TokenType {
	return ERC20Tokens[token]
}

// ToBaseAmount 转换指定代币的最小单位为基本单位
func ToBaseAmount(token TokenType, amount *big.Int) *big.Float {
	decimalDiv := new(big.Float).SetInt(new(big.Int).Exp(
		big.NewInt(10),
		big.NewInt(TokenDecimals[token]),
		nil,
	))
	return new(big.Float).Quo(new(big.Float).SetInt(amount), decimalDiv)
}

// ToSmallestAmount 转换指定代币的基本单位为最小单位
func ToSmallestAmount(token TokenType, amount *big.Float) *big.Int {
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
	return []TokenType{TokenTRON, TokenBNB}
}
