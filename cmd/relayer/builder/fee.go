package builder

import (
	"fmt"
	"math/big"
	"time"

	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/oracle/price"
	"github.com/st-chain/me-bridge/relayer"
)

// NewFeeCalculatorFromConfig 使用配置创建费用计算器
func NewFeeCalculatorFromConfig(oracle price.Oracle, conf *config.FeeCalculatorConfig) (relayer.FeeCalculator, error) {
	var ok bool

	fixedFee := new(big.Float).SetInt64(0)
	if conf.FixedFee != "" {
		fixedFee, ok = new(big.Float).SetString(conf.FixedFee)
		if !ok {
			return nil, fmt.Errorf("invalid fixed fee: %s", conf.FixedFee)
		}
	}

	percentagePay := new(big.Float).SetInt64(0)
	if conf.PercentagePay != "" {
		percentagePay, ok = new(big.Float).SetString(conf.PercentagePay)
		if !ok {
			return nil, fmt.Errorf("invalid percentage pay: %s", conf.PercentagePay)
		}
	}

	minFee := new(big.Float).SetInt64(0)
	if conf.MinFee != "" {
		minFee, ok = new(big.Float).SetString(conf.MinFee)
		if !ok {
			return nil, fmt.Errorf("invalid min fee: %s", conf.MinFee)
		}
	}

	maxFee := new(big.Float).SetInt64(0)
	if conf.MaxFee != "" {
		maxFee, ok = new(big.Float).SetString(conf.MaxFee)
		if !ok {
			return nil, fmt.Errorf("invalid max fee: %s", conf.MaxFee)
		}
	}

	return relayer.NewComplexFeeCalculator(
		oracle,
		fixedFee,
		percentagePay,
		minFee,
		maxFee,
	), nil
}

// NewPriceOracleFromConfig 使用配置创建价格预言机
func NewPriceOracleFromConfig(conf *config.PriceOracleConfig) (price.Oracle, error) {
	// 支持的代币列表
	tokens := common.DefaultTokens()

	// 创建交易所实例
	exchanges := []price.Exchange{}
	for _, exConf := range conf.Exchanges {
		exchange, err := ExchangeFactory(exConf.Name, exConf)
		if err != nil {
			return nil, fmt.Errorf("failed to create exchange %s: %w", exConf.Name, err)
		}
		exchanges = append(exchanges, exchange)
	}

	// 创建初始价格数据
	initPrice := make(map[common.TokenType]*price.PriceData)
	for _, priceData := range conf.PriceDatas {
		initPrice[priceData.Token] = &price.PriceData{
			Token:     priceData.Token,
			Price:     big.NewFloat(priceData.Price),
			Timestamp: time.Now(),
		}
	}

	// 创建价格数据过滤器
	filter := price.NewFilter(conf.OutlierThreshold, int(conf.MinSources))

	// 创建价格预言机
	return price.NewPriceOracle(
		tokens,
		exchanges,
		initPrice,
		filter,
		time.Duration(conf.PriceAge)*time.Second,
		time.Duration(conf.UpdateInterval)*time.Second,
		conf.UpdateDamping,
	), nil
}

// ExchangeFactory 根据名称和配置创建交易所实例
func ExchangeFactory(name string, conf *config.ExchangeConfig) (price.Exchange, error) {
	switch name {
	case "binance":
		return price.NewBinanceExchange(conf.Weight), nil
	case "huobi":
		return price.NewHuobiExchange(conf.Weight), nil
	case "okx":
		return price.NewOKXExchange(conf.Weight), nil
	default:
		return nil, fmt.Errorf("unknown exchange: %s", name)
	}
}
