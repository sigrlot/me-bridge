package price

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/st-chain/me-bridge/common"
)

var DefaultTimeout = 30 * time.Second

// Exchange 定义交易所接口
type Exchange interface {
	// Name 返回交易所名称
	Name() string

	// GetPrice 获取指定代币的USDT价格
	GetPrice(ctx context.Context, token common.TokenType) (*PricePoint, error)

	// IsHealthy 检查交易所API健康状态
	IsHealthy(ctx context.Context) bool
}

// BaseExchange 基础交易所结构体
type BaseExchange struct {
	name      string
	baseURL   string
	apiKey    string
	weight    float64                     // 基础权重
	coinPairs map[common.TokenType]string // 代币对应的USDT交易对名称
	timeout   time.Duration
	client    *http.Client
}

func (e *BaseExchange) Name() string {
	return e.name
}

// BinanceExchange 币安交易所API实现
type BinanceExchange struct {
	BaseExchange
}

// NewBinanceExchange 创建币安API实例
func NewBinanceExchange(weight float64) *BinanceExchange {
	return &BinanceExchange{
		BaseExchange: BaseExchange{
			name:    "bainance",
			baseURL: "https://api.binance.com",
			apiKey:  "",
			weight:  weight,
			coinPairs: map[common.TokenType]string{
				common.TokenTRON: "TRXUSDT",
				common.TokenBNB:  "BNBUSDT",
			},
			timeout: DefaultTimeout,
			client: &http.Client{
				Timeout: DefaultTimeout,
			},
		},
	}
}

func (e *BinanceExchange) GetPrice(ctx context.Context, token common.TokenType) (*PricePoint, error) {
	symbol := e.coinPairs[token]
	url := fmt.Sprintf("%s/api/v3/ticker/price?symbol=%s", e.baseURL, symbol)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request for Binance price: %w", err)
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute HTTP request to Binance API: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body from Binance API: %w", err)
	}

	var result struct {
		Symbol string `json:"symbol"`
		Price  string `json:"price"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse Binance API response: %w", err)
	}

	price, ok := new(big.Float).SetString(result.Price)
	if !ok {
		return nil, fmt.Errorf("invalid price format: %s", result.Price)
	}

	return &PricePoint{
		Exchange:  e.name,
		Token:     token,
		Price:     price,
		Timestamp: time.Now(),
		Weight:    e.weight,
	}, nil
}

func (e *BinanceExchange) IsHealthy(ctx context.Context) bool {
	url := fmt.Sprintf("%s/api/v3/ping", e.baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == 200
}

// OKXExchange 欧易交易所API实现
type OKXExchange struct {
	BaseExchange
}

func NewOKXExchange(weight float64) *OKXExchange {
	return &OKXExchange{
		BaseExchange: BaseExchange{
			name:    "okx",
			baseURL: "https://www.okx.com",
			apiKey:  "",
			weight:  weight,
			coinPairs: map[common.TokenType]string{
				common.TokenTRON: "TRX-USDT",
				common.TokenBNB:  "BNB-USDT",
			},
			timeout: DefaultTimeout,
			client: &http.Client{
				Timeout: DefaultTimeout,
			},
		},
	}
}

func (e *OKXExchange) GetPrice(ctx context.Context, token common.TokenType) (*PricePoint, error) {
	instId := e.coinPairs[token]
	url := fmt.Sprintf("%s/api/v5/market/ticker?instId=%s", e.baseURL, instId)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request for OKX price: %w", err)
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute HTTP request to OKX API: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body from OKX API: %w", err)
	}

	var result struct {
		Code string `json:"code"`
		Data []struct {
			InstId    string `json:"instId"`
			Last      string `json:"last"`
			LastSz    string `json:"lastSz"`
			AskPx     string `json:"askPx"`
			BidPx     string `json:"bidPx"`
			Open24h   string `json:"open24h"`
			High24h   string `json:"high24h"`
			Low24h    string `json:"low24h"`
			Vol24h    string `json:"vol24h"`
			VolCcy24h string `json:"volCcy24h"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse OKX API response: %w", err)
	}

	if result.Code != "0" || len(result.Data) == 0 {
		return nil, fmt.Errorf("invalid response from OKX API")
	}

	price, ok := new(big.Float).SetString(result.Data[0].Last)
	if !ok {
		return nil, fmt.Errorf("invalid price format: %s", result.Data[0].Last)
	}

	return &PricePoint{
		Exchange:  e.name,
		Token:     token,
		Price:     price,
		Timestamp: time.Now(),
		Weight:    e.weight,
	}, nil
}

func (e *OKXExchange) IsHealthy(ctx context.Context) bool {
	url := fmt.Sprintf("%s/api/v5/public/time", e.baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == 200
}

// HuobiExchange 火币交易所API实现
type HuobiExchange struct {
	BaseExchange
}

func NewHuobiExchange(weight float64) *HuobiExchange {
	return &HuobiExchange{
		BaseExchange: BaseExchange{
			name:    "huobi",
			baseURL: "https://api.huobi.pro",
			apiKey:  "",
			weight:  weight,
			coinPairs: map[common.TokenType]string{
				common.TokenTRON: "trxusdt",
				common.TokenBNB:  "bnbusdt",
			},
			timeout: DefaultTimeout,
			client: &http.Client{
				Timeout: DefaultTimeout,
			},
		},
	}
}

func (e *HuobiExchange) GetPrice(ctx context.Context, token common.TokenType) (*PricePoint, error) {
	symbol := e.coinPairs[token]
	url := fmt.Sprintf("%s/market/detail/merged?symbol=%s", e.baseURL, symbol)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request for Huobi price: %w", err)
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute HTTP request to Huobi API: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body from Huobi API: %w", err)
	}

	var result struct {
		Status string `json:"status"`
		Tick   struct {
			Close float64 `json:"close"`
			High  float64 `json:"high"`
			Low   float64 `json:"low"`
			Open  float64 `json:"open"`
			Vol   float64 `json:"vol"`
		} `json:"tick"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse Huobi API response: %w", err)
	}

	if result.Status != "ok" {
		return nil, fmt.Errorf("invalid response from Huobi API")
	}

	price := big.NewFloat(result.Tick.Close)

	return &PricePoint{
		Exchange:  e.name,
		Token:     token,
		Price:     price,
		Timestamp: time.Now(),
		Weight:    e.weight,
	}, nil
}

func (e *HuobiExchange) IsHealthy(ctx context.Context) bool {
	url := fmt.Sprintf("%s/v1/common/timestamp", e.baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == 200
}

// UniswapExchange UniswapExchange V3 API实现（通过The Graph）
type UniswapExchange struct {
	BaseExchange
}

func NewUniswapExchange(weight float64) *UniswapExchange {
	return &UniswapExchange{
		BaseExchange: BaseExchange{
			name:    "uniswap",
			baseURL: "https://api.thegraph.com/subgraphs/name/uniswap/uniswap-v3",
			apiKey:  "",
			weight:  weight,
			coinPairs: map[common.TokenType]string{
				common.TokenTRON: "", // 需要在以太坊上有对应的代币地址
				common.TokenBNB:  "", // 需要在以太坊上有对应的代币地址
			},
			timeout: DefaultTimeout,
			client: &http.Client{
				Timeout: DefaultTimeout,
			},
		},
	}
}

func (e *UniswapExchange) GetPrice(ctx context.Context, token common.TokenType) (*PricePoint, error) {
	tokenAddress := e.coinPairs[token]
	if tokenAddress == "" {
		return nil, fmt.Errorf("unsupported token for Uniswap: %s", token)
	}

	query := fmt.Sprintf(`{
		pools(where: {token0: "%s", token1: "0xa0b86a33e6c7d0e3c44b6b2b6ab55b14c4da7c21"}, orderBy: totalValueLockedUSD, orderDirection: desc, first: 1) {
			token0Price
			token1Price
		}
	}`, tokenAddress)

	requestBody := map[string]string{
		"query": query,
	}

	jsonBody, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal GraphQL query for Uniswap: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", e.baseURL, strings.NewReader(string(jsonBody)))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request for Uniswap price: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute HTTP request to Uniswap GraphQL API: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body from Uniswap GraphQL API: %w", err)
	}

	var result struct {
		Data struct {
			Pools []struct {
				Token0Price string `json:"token0Price"`
				Token1Price string `json:"token1Price"`
			} `json:"pools"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse Uniswap GraphQL response: %w", err)
	}

	if len(result.Data.Pools) == 0 {
		return nil, fmt.Errorf("no pools found for token %s", token)
	}

	// 使用token0Price（假设token0是我们查询的代币）
	priceStr := result.Data.Pools[0].Token0Price
	price, ok := new(big.Float).SetString(priceStr)
	if !ok {
		return nil, fmt.Errorf("invalid price format: %s", priceStr)
	}

	return &PricePoint{
		Exchange:  e.name,
		Token:     token,
		Price:     price,
		Timestamp: time.Now(),
		Weight:    e.weight,
	}, nil
}

func (e *UniswapExchange) IsHealthy(ctx context.Context) bool {
	query := `{ _meta { block { number } } }`
	requestBody := map[string]string{
		"query": query,
	}

	jsonBody, _ := json.Marshal(requestBody)
	req, err := http.NewRequest("POST", e.baseURL, strings.NewReader(string(jsonBody)))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == 200
}

func DefaultExchanges() []Exchange {
	return []Exchange{
		NewBinanceExchange(1.2),
		NewOKXExchange(1),
		NewHuobiExchange(0.8),
		// NewUniswapExchange(),
	}
}
