package builder

import (
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/relayer"
)

// FeeCalculatorFactory 使用配置创建费用计算器
func FeeCalculatorFactory(conf config.FeeCalculatorConfig) (relayer.FeeCalculator, error) {
	return nil, nil
}
