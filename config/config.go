package config

import (
	"errors"
	"fmt"

	"github.com/st-chain/me-bridge/common"
)

// ServerConfig 定义服务器总配置
type ServerConfig struct {
	API      *APIConfig         `yaml:"api" json:"api"`                   // API 服务器配置(当前未使用)
	Relay    *RelayConfig       `yaml:"relays" json:"relays"`             // 中继器配置列表
	Oracle   *PriceOracleConfig `yaml:"price_oracle" json:"price_oracle"` // 价格预言机配置
	Postgres *PostgresConfig    `yaml:"postgres" json:"postgres"`         // PostgreSQL 配置
	Logger   *LogConfig         `yaml:"logger" json:"logger"`             // 日志配置，默认值：nil（使用默认日志配置）
	Trace    *TraceConfig       `yaml:"trace" json:"trace"`               // 链路追踪配置(当前未使用)
}

// Verify 验证服务器配置
func (c *ServerConfig) Verify() error {
	if c.Relay == nil || c.Oracle == nil || c.Postgres == nil {
		return errors.New("relay, oracle, postgres config cannot be nil")
	}

	if err := c.Relay.Verify(); err != nil {
		return fmt.Errorf("relay config error: %w", err)
	}
	if err := c.Oracle.Verify(); err != nil {
		return fmt.Errorf("price oracle config error: %w", err)
	}
	if err := c.Postgres.Verify(); err != nil {
		return fmt.Errorf("postgres config error: %w", err)
	}
	if c.API != nil {
		if err := c.API.Verify(); err != nil {
			return fmt.Errorf("api config error: %w", err)
		}
	}
	if c.Logger != nil {
		if err := c.Logger.Verify(); err != nil {
			return fmt.Errorf("logger config error: %w", err)
		}
	}
	if c.Trace != nil {
		if err := c.Trace.Verify(); err != nil {
			return fmt.Errorf("trace config error: %w", err)
		}
	}
	return nil
}

// APIConfig 定义 API 服务器配置
type APIConfig struct {
	IP      string `yaml:"ip" json:"ip"`           // 服务器IP地址
	Port    uint32 `yaml:"port" json:"port"`       // 服务器端口
	Timeout uint32 `yaml:"timeout" json:"timeout"` // 超时时间（秒），默认值：30
}

// Verify 验证 API 配置
func (c *APIConfig) Verify() error {
	if c.Port == 0 || c.Port > 65535 {
		return errors.New("api port must be between 1 and 65535")
	}
	return nil
}

// RelayConfig 定义跨链桥配置
type RelayConfig struct {
	Name      string          `yaml:"name" json:"name"`             // 跨链桥名称
	GravityId string          `yaml:"gravity_id" json:"gravity_id"` // 跨链桥ID
	Tokens    []TokenConfig   `yaml:"tokens" json:"tokens"`         // 支持跨链的代币
	Source    *EndpointConfig `yaml:"source" json:"source"`         // 源端点配置
	Target    *EndpointConfig `yaml:"target" json:"target"`         // 目标端点配置
}

// Verify 验证中继器配置
func (c *RelayConfig) Verify() error {
	if c.Name == "" || c.GravityId == "" {
		return errors.New("relay name and gravity_id cannot be empty")
	}
	if len(c.Tokens) == 0 {
		return errors.New("tokens config is empty")
	}
	for i, token := range c.Tokens {
		if err := token.Verify(); err != nil {
			return fmt.Errorf("token[%d] error: %w", i, err)
		}
	}
	if c.Source == nil || c.Target == nil {
		return errors.New("source and target endpoint config cannot be nil")
	}
	if err := c.Source.Verify(); err != nil {
		return fmt.Errorf("source endpoint error: %w", err)
	}
	if err := c.Target.Verify(); err != nil {
		return fmt.Errorf("target endpoint error: %w", err)
	}
	return nil
}

// TokenConfig 定义支持跨链的代币配置
type TokenConfig struct {
	Symbol  string `yaml:"symbol" json:"symbol"`   // 代币符号
	Decimal uint8  `yaml:"decimal" json:"decimal"` // 代币精度
	Address string `yaml:"address" json:"address"` // 合约地址（当前留空）
}

// Verify 验证代币配置
func (c *TokenConfig) Verify() error {
	if c.Symbol == "" {
		return errors.New("token symbol cannot be empty")
	}
	if c.Decimal == 0 {
		return errors.New("token decimals cannot be zero")
	}

	return nil
}

// EndpointConfig 定义跨链桥端点配置
type EndpointConfig struct {
	Type          string               `yaml:"type" json:"type"`                         // 类型，支持 "source", "target"
	Network       string               `yaml:"network" json:"network"`                   // 链名称，如 "ethereum", "bsc", "tron"  // 需要保持和链上一致
	ChainID       string               `yaml:"chain_id" json:"chain_id"`                 // 链 ID
	ContractAddr  string               `yaml:"contract_address" json:"contract_address"` // 合约地址
	InitHeight    uint64               `yaml:"init_height" json:"init_height"`           // 初始高度(跨链合约和模块数据就绪的高度)
	Parse         *ParseConfig         `yaml:"parse_config" json:"parse_config"`         // 解析配置
	MaxHeightLag  uint64               `yaml:"max_height_lag" json:"max_height_lag"`     // 最大区块落后高度(用于节点自检报警)，默认值：20
	MinBalance    string               `yaml:"min_balance" json:"min_balance"`           // 最小余额预留，单位为链上最小单位，默认值：0（不检查余额）
	MaxGasPrice   uint64               `yaml:"max_gas_price" json:"max_gas_price"`       // 最大 Gas 价格，单位为链上最小单位，默认值：0（不限制最大 Gas 价格）
	MaxTxWaitTime uint64               `yaml:"max_tx_wait_time" json:"max_tx_wait_time"` // 最大交易等待上链时间（秒），默认值：120
	Signer        *SignerConfig        `yaml:"signer" json:"signer"`                     // 签名器配置
	FeeCalculator *FeeCalculatorConfig `yaml:"fee_calculator" json:"fee_calculator"`     // 费用计算器配置，默认值：nil（不收取跨链到该端点的费用）

	Clients []*ClientConfig `yaml:"clients" json:"clients"` // 目标节点配置列表，会根据该配置生成节点集群
	Timeout int64           `yaml:"timeout" json:"timeout"` // 连接超时时间（秒），默认值：30
}

// Verify 验证端点配置
func (c *EndpointConfig) Verify() error {
	if c.Type == "" || c.Network == "" || c.ChainID == "" {
		return errors.New("endpoint type, network, chain_id cannot be empty")
	}
	// meta 网络类型不需要合约地址
	if c.Network != "meta" && c.ContractAddr == "" {
		return errors.New("contract_address cannot be empty for non-meta networks")
	}
	if c.Parse == nil || c.Signer == nil {
		return errors.New("parse and signer config cannot be nil")
	}
	if err := c.Parse.Verify(); err != nil {
		return fmt.Errorf("parse config error: %w", err)
	}
	if err := c.Signer.Verify(); err != nil {
		return fmt.Errorf("signer config error: %w", err)
	}
	if c.FeeCalculator != nil {
		if err := c.FeeCalculator.Verify(); err != nil {
			return fmt.Errorf("fee calculator config error: %w", err)
		}
	}
	if len(c.Clients) == 0 {
		return errors.New("clients config is empty")
	}
	for i, client := range c.Clients {
		if client == nil {
			return fmt.Errorf("client[%d] cannot be nil", i)
		}
		if err := client.Verify(); err != nil {
			return fmt.Errorf("client[%d] error: %w", i, err)
		}
	}
	return nil
}

type ParseConfig struct {
	FromHeight    uint64 `yaml:"from_height" json:"from_height"`         // 起始监听高度
	ToHeight      uint64 `yaml:"to_height" json:"to_height"`             // 结束监听高度，默认值：0（持续监听）  // 当前未使用
	ConfirmBlocks uint32 `yaml:"confirm_blocks" json:"confirm_blocks"`   // 确认块数，默认值：0（交易需要等待一定区块后才会被认为具有确定性）
	ParseMode     string `yaml:"parse_mode" json:"parse_mode"`           // 解析模式，支持 "store_only", "execute"  // 当前未使用
	ParseInterval uint64 `yaml:"parse_interval" json:"parse_interval"`   // 解析间隔（毫秒），默认值：0
	IsIgnoreError bool   `yaml:"is_ignore_error" json:"is_ignore_error"` // 是否忽略事件解析过程中出现的错误，"true:忽略并继续运行", "false:失败并触发错误恢复机制"
}

// Verify 验证解析配置
func (c *ParseConfig) Verify() error {
	if c.ToHeight > 0 && c.ToHeight < c.FromHeight {
		return errors.New("to_height must be greater than or equal to from_height")
	}
	if c.ParseMode != "store_only" && c.ParseMode != "execute" {
		return errors.New("parse_mode must be 'store_only' or 'execute'")
	}
	return nil
}

// ClientConfig 定义目标节点配置
type ClientConfig struct {
	Name    string `yaml:"name" json:"name"`         // 节点名称
	GRPCURL string `yaml:"grpc_url" json:"grpc_url"` // gRPC 地址
	RPCURL  string `yaml:"rpc_url" json:"rpc_url"`   // RPC 地址
	WSURL   string `yaml:"ws_url" json:"ws_url"`     // WebSocket 地址  // 当前未使用
}

// Verify 验证客户端配置
func (c *ClientConfig) Verify() error {
	if c.Name == "" {
		return errors.New("client name is empty")
	}
	if c.GRPCURL == "" && c.RPCURL == "" && c.WSURL == "" {
		return errors.New("at least one connection url (grpc, rpc, ws) must be provided")
	}
	return nil
}

// SignerConfig 定义签名器配置
type SignerConfig struct {
	// 签名器类型，支持：
	// "local"：从环境变量中获取本地私钥进行交易签名，环境变量命名规则：{ENDPOINTTYPE：SOURCE/TARGET}_PRIVATE_KEY
	// "grpc"：使用远程grpc签名服务对交易进行签名，需要从环境变量中获取鉴权私钥签名消息，环境变量命名规则：{ENDPOINTTYPE：SOURCE/TARGET}_VERIFY_KEY
	Type string `yaml:"type" json:"type"`
	// 服务路径：
	// 当 Type 为 "local" 时，不使用该字段
	// 当 Type 为 "grpc" 时，表示 gRPC 服务器地址（格式为 "host:port"）
	Path string `yaml:"path" json:"path"`
}

// Verify 验证签名器配置
func (c *SignerConfig) Verify() error {
	if c.Type != "grpc" && c.Type != "local" {
		return errors.New("signer type must be 'grpc' or 'local'")
	}
	if c.Type == "grpc" && c.Path == "" {
		return errors.New("signer path is empty for grpc type")
	}
	return nil
}

// FeeCalculatorConfig 定义费用计算器配置
type FeeCalculatorConfig struct {
	FixedFee      string `yaml:"fixed_fee" json:"fixed_fee"`           // 固定费用，默认值：0
	PercentagePay string `yaml:"percentage_pay" json:"percentage_pay"` // 百分比费用（0.01表示1%），默认值：0
	MinFee        string `yaml:"min_fee" json:"min_fee"`               // 最小费用，默认值：0（不进行最小费用限制）
	MaxFee        string `yaml:"max_fee" json:"max_fee"`               // 最大费用，默认值：0（不进行最大费用限制）
}

// Verify 验证费用计算器配置
func (c *FeeCalculatorConfig) Verify() error {
	if c.FixedFee == "" && c.PercentagePay == "" && c.MinFee == "" && c.MaxFee == "" {
		return errors.New("at least one fee type must be configured")
	}
	return nil
}

// PriceOracleConfig 定义价格预言机配置
type PriceOracleConfig struct {
	Exchanges        []*ExchangeConfig  `yaml:"exchanges" json:"exchanges"`                 // 交易所配置列表
	PriceDatas       []*PriceDataConfig `yaml:"price_datas" json:"price_datas"`             // 初始价格数据，网络正常情况下会被替换（仅用于测试环节，避免网络原因导致无法获取价格）
	UpdateInterval   uint64             `yaml:"update_interval" json:"update_interval"`     // 更新间隔（秒），默认值：60
	PriceAge         uint64             `yaml:"price_age" json:"price_age"`                 // 价格有效期（秒），默认值：43200（12小时）
	MinSources       uint               `yaml:"min_sources" json:"min_sources"`             // 最少数据源数量，默认值：0（不限制数据源数量）
	OutlierThreshold float64            `yaml:"outlier_threshold" json:"outlier_threshold"` // 离散性过滤偏差系数（0.1表示偏差10%），数据源必须>=3个才会生效，取值范围（0 ~ 1），默认值：0（不进行离散性过滤）
	UpdateDamping    float64            `yaml:"update_damping" json:"update_damping"`       // 更新阻尼系数（0.1表示最大变化10%），取值范围（0 ~ 1），默认值：0（不进行阻尼限制）
}

func (c *PriceOracleConfig) Verify() error {
	if len(c.Exchanges) == 0 {
		return errors.New("price oracle exchanges config is empty")
	}
	for i, exchange := range c.Exchanges {
		if exchange == nil {
			return fmt.Errorf("exchange[%d] cannot be nil", i)
		}
		if err := exchange.Verify(); err != nil {
			return fmt.Errorf("exchange[%d] error: %w", i, err)
		}
	}
	if c.OutlierThreshold < 0 || c.OutlierThreshold > 1 {
		return errors.New("outlier_threshold must be between 0 and 1")
	}
	if c.UpdateDamping < 0 || c.UpdateDamping > 1 {
		return errors.New("update_damping must be between 0 and 1")
	}
	return nil
}

// ExchangeConfig 定义交易所配置
type ExchangeConfig struct {
	Name   string  `yaml:"name" json:"name"`     // 交易所名称，支持："binance", "huobi", "okx"
	Weight float64 `yaml:"weight" json:"weight"` // 权重，用于计算加权价格
}

func (c *ExchangeConfig) Verify() error {
	if c.Name == "" {
		return errors.New("exchange name is empty")
	}
	validExchanges := map[string]bool{"binance": true, "huobi": true, "okx": true}
	if !validExchanges[c.Name] {
		return errors.New("exchange name must be 'binance', 'huobi', or 'okx'")
	}
	if c.Weight == 0 {
		return errors.New("exchange weight must be greater than 0")
	}
	return nil
}

type PriceDataConfig struct {
	Token common.TokenType `yaml:"token" json:"token"` // 代币符号，仅支持"BNB", "TRX"
	Price float64          `yaml:"price" json:"price"` // USD 价格
}

func (c *PriceDataConfig) Verify() error {
	if c.Token == "" {
		return errors.New("token is empty")
	}
	if c.Price <= 0 {
		return errors.New("price must be greater than 0")
	}
	return nil
}

// PostgresConfig 定义 PostgreSQL 数据库配置
type PostgresConfig struct {
	Host         string `yaml:"host" json:"host"`                     // 数据库主机地址
	Port         string `yaml:"port" json:"port"`                     // 数据库端口
	User         string `yaml:"user" json:"user"`                     // 用户名
	Password     string `yaml:"password" json:"password"`             // 密码
	Database     string `yaml:"database" json:"database"`             // 数据库名
	Timeout      uint64 `yaml:"timeout" json:"timeout"`               // 连接超时时间（秒），默认值：30
	MaxOpenConns uint32 `yaml:"max_open_conns" json:"max_open_conns"` // 最大打开连接数，默认值：100
	MaxIdleConns uint32 `yaml:"max_idle_conns" json:"max_idle_conns"` // 最大空闲连接数，默认值：10
}

// Verify 验证 PostgreSQL 配置
func (c *PostgresConfig) Verify() error {
	if c.Host == "" || c.Port == "" || c.User == "" || c.Password == "" || c.Database == "" {
		return errors.New("postgres host, port, user, password, database cannot be empty")
	}
	if c.MaxIdleConns > c.MaxOpenConns {
		return errors.New("max_idle_conns cannot be greater than max_open_conns")
	}
	return nil
}

// TraceConfig 定义链路追踪配置
type TraceConfig struct {
	Host       string  `yaml:"host" json:"host"`               // Jaeger 服务地址
	Enable     bool    `yaml:"enable" json:"enable"`           // 是否启用追踪
	SampleRate float32 `yaml:"sample_rate" json:"sample_rate"` // 采样率，默认值：0.1
}

// Verify 验证追踪配置
func (c *TraceConfig) Verify() error {
	if c.Enable && c.Host == "" {
		return errors.New("trace host is empty when enabled")
	}
	if c.SampleRate < 0 || c.SampleRate > 1 {
		return errors.New("trace sample_rate must be between 0 and 1")
	}
	return nil
}

type LogConfig struct {
	Level    string `yaml:"level" json:"level"`       // trace, debug, info, warn, error, fatal, panic
	Format   string `yaml:"format" json:"format"`     // json, console, beut
	Output   string `yaml:"output" json:"output"`     // stdout, stderr, file
	Filename string `yaml:"filename" json:"filename"` // log file name (when output is file)
}

// Verify 验证日志配置
func (c *LogConfig) Verify() error {
	validLevels := map[string]bool{
		"trace": true, "debug": true, "info": true, "warn": true,
		"error": true, "fatal": true, "panic": true,
	}
	if !validLevels[c.Level] {
		return errors.New("invalid log level")
	}
	validFormats := map[string]bool{"json": true, "console": true, "beut": true, "ethereum": true}
	if !validFormats[c.Format] {
		return errors.New("invalid log format")
	}
	validOutputs := map[string]bool{"stdout": true, "stderr": true, "file": true}
	if !validOutputs[c.Output] {
		return errors.New("invalid log output")
	}
	if c.Output == "file" && c.Filename == "" {
		return errors.New("log filename is empty when output is file")
	}
	return nil
}
