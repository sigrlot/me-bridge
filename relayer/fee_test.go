package relayer

import (
	"errors"
	"math/big"
	"testing"

	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/oracle/price"
	"github.com/stretchr/testify/assert"
)

// TestNewComplexFeeCalculator 测试创建复合费用计算器
func TestNewComplexFeeCalculator(t *testing.T) {
	oracle := price.NewPriceOracle([]common.TokenType{}, []price.Exchange{}, nil, nil, 0, 0, 0)
	fixedFee := big.NewFloat(1.0)
	percentage := big.NewFloat(0.01)
	minFee := big.NewFloat(0.5)
	maxFee := big.NewFloat(10.0)

	// 创建费用计算器，并验证其属性
	calculator := NewComplexFeeCalculator(oracle, fixedFee, percentage, minFee, maxFee)
	assert.NotNil(t, calculator)
	assert.NotNil(t, calculator.priceOracle)
	assert.Equal(t, fixedFee, calculator.fixedFee)
	assert.Equal(t, percentage, calculator.percentagePay)
	assert.Equal(t, minFee, calculator.minFee)
	assert.Equal(t, maxFee, calculator.maxFee)
}

// TestComplexFeeCalculator_CalculateFee 测试同时使用最小和最大费用限制
func TestComplexFeeCalculator_CalculateFee(t *testing.T) {
	tests := []struct {
		name        string
		tokenPrice  float64
		amount      float64
		fixedFee    float64
		percentage  float64
		minFee      float64
		maxFee      float64
		expectedFee float64
	}{
		// 收取固定费用和百分比费用，无最大最小限制
		{
			name:        "fee without limits",
			tokenPrice:  100.0,
			amount:      10.0,
			fixedFee:    5,
			percentage:  0.01,
			minFee:      0,
			maxFee:      0,
			expectedFee: 15.0,
		},
		// 收取固定费用和百分比费用，有最大最小限制（但在范围内）
		{
			name:        "fee within limits",
			tokenPrice:  100.0,
			amount:      10.0,
			fixedFee:    5,
			percentage:  0.01,
			minFee:      10,
			maxFee:      20,
			expectedFee: 15.0,
		},
		// 收取最高费用
		{
			name:        "fee with max limit",
			tokenPrice:  100.0,
			amount:      1000.0,
			fixedFee:    5,
			percentage:  0.01,
			minFee:      10.0,
			maxFee:      20.0,
			expectedFee: 20.0,
		},
		// 收取最低费用
		{
			name:        "fee with min limit",
			tokenPrice:  100.0,
			amount:      1.0,
			fixedFee:    5.0,
			percentage:  0.01,
			minFee:      10.0,
			maxFee:      20.0,
			expectedFee: 10.0,
		},
		// 大额高精度费用计算
		{
			name:        "high precision fee",
			tokenPrice:  871265465.23144235,
			amount:      1259654.654321,
			fixedFee:    5.0,
			percentage:  0.01,
			minFee:      0,
			maxFee:      0,
			expectedFee: 10974935984284.377,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oracle := price.NewMockOracle()
			oracle.SetPrice(common.TokenType("TOKEN"), &price.PriceData{Price: big.NewFloat(tt.tokenPrice)})

			calculator := NewComplexFeeCalculator(
				oracle,
				big.NewFloat(tt.fixedFee),
				big.NewFloat(tt.percentage),
				big.NewFloat(tt.minFee),
				big.NewFloat(tt.maxFee),
			)

			fee, err := calculator.CalculateFee(common.TokenType("TOKEN"), big.NewFloat(tt.amount))
			assert.NoError(t, err)
			assert.NotNil(t, fee)

			expected := big.NewFloat(tt.expectedFee)
			assert.Equal(t, 0, fee.Cmp(expected), "expected fee %s, got %s", expected.String(), fee.String())
		})
	}
}

// TestComplexFeeCalculator_CalculateFee_MultipleTokens 测试多个代币
func TestComplexFeeCalculator_CalculateFee_MultipleTokens(t *testing.T) {
	mock := price.NewMockOracle()
	mock.SetPrice(common.TokenType("ETH"), &price.PriceData{Price: big.NewFloat(2000.0)})
	mock.SetPrice(common.TokenType("BTC"), &price.PriceData{Price: big.NewFloat(50000.0)})
	mock.SetPrice(common.TokenType("USDT"), &price.PriceData{Price: big.NewFloat(1.0)})

	calculator := NewComplexFeeCalculator(
		mock,
		big.NewFloat(1.0),
		big.NewFloat(0.01),
		big.NewFloat(2.0),
		nil,
	)

	tests := []struct {
		token       common.TokenType
		amount      float64
		expectedFee float64
	}{
		{
			token:       common.TokenType("ETH"),
			amount:      1.0,
			expectedFee: 21.0, // 2000 * 0.01 + 1.0
		},
		{
			token:       common.TokenType("BTC"),
			amount:      0.1,
			expectedFee: 51.0, // 5000 * 0.01 + 1.0
		},
		{
			token:       common.TokenType("USDT"),
			amount:      100.0,
			expectedFee: 2.0, // 100 * 0.01 + 1.0 = 2.0, min fee is 2.0
		},
	}

	for _, tt := range tests {
		t.Run(string(tt.token), func(t *testing.T) {
			fee, err := calculator.CalculateFee(tt.token, big.NewFloat(tt.amount))

			assert.NoError(t, err)
			assert.NotNil(t, fee)

			expected := big.NewFloat(tt.expectedFee)
			assert.Equal(t, 0, fee.Cmp(expected), "expected fee %s, got %s", expected.String(), fee.String())
		})
	}
}

// TestComplexFeeCalculator_CalculateFee_UnknownToken 测试获取未知代币的价格
func TestComplexFeeCalculator_CalculateFee_UnknownToken(t *testing.T) {
	mock := price.NewMockOracle()
	mock.SetPrice(common.TokenType("TOKEN"), &price.PriceData{Price: big.NewFloat(100.0)})

	calculator := NewComplexFeeCalculator(
		mock,
		big.NewFloat(1.0),
		big.NewFloat(0.01),
		nil,
		nil,
	)

	fee, err := calculator.CalculateFee(common.TokenType("UNKNOWN_TOKEN"), big.NewFloat(10.0))

	assert.Error(t, err)
	assert.Nil(t, fee)
	assert.Equal(t, "failed to estimate value for fee calculation: token not found", err.Error())
}

// TestComplexFeeCalculator_CalculateFee_PriceOracleError 测试价格预言机返回错误
func TestComplexFeeCalculator_CalculateFee_PriceOracleError(t *testing.T) {
	mock := price.NewMockOracle()
	mock.SetError(errors.New("price oracle unavailable"))

	calculator := NewComplexFeeCalculator(
		mock,
		big.NewFloat(1.0),
		big.NewFloat(0.01),
		nil,
		nil,
	)

	fee, err := calculator.CalculateFee(common.TokenType("TOKEN"), big.NewFloat(10.0))

	assert.Error(t, err)
	assert.Nil(t, fee)
	assert.Equal(t, "failed to estimate value for fee calculation: price oracle unavailable", err.Error())
}
