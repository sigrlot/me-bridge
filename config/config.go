package config

import "google.golang.org/genproto/googleapis/devtools/source/v1"

// APIConfig 定义 API 服务器配置
type APIConfig struct {
	IP      string `yaml:"ip" json:"ip"`           // 服务器IP地址
	Port    int32  `yaml:"port" json:"port"`       // 服务器端口
	Timeout int32  `yaml:"timeout" json:"timeout"` // 超时时间（秒）
}

// SignerConfig 定义签名器配置
type SignerConfig struct {
	Type   string `yaml:"type" json:"type"`     // 签名器类型，支持："ipcServer"
	Config any    `yaml:"config" json:"config"` // 具体签名器配置
}

type FeeCalculatorConfig struct {
	Type   string `yaml:"type" json:"type"`     // 费用计算器类型，支持："fixed"
	Config any    `yaml:"config" json:"config"` // 具体费用计算器配置
}

// NetworkConfig 定义区块链配置
type NetworkConfig struct {
	Name          string         `yaml:"network" json:"network"`               // 网络名称，如 "ethereum", "bsc", "tron"  // 需要保持和链上一致
	ChainID       string         `yaml:"chain_id" json:"chain_id"`             // 链 ID
	MaxConns      int32          `yaml:"max_conns" json:"max_conns"`           // 最大连接数  // TODO: 未使用
	Timeout       int64          `yaml:"timeout" json:"timeout"`               // 连接超时时间（毫秒）
	MaxRetries    int32          `yaml:"max_retries" json:"max_retries"`       // 最大重试次数  // TODO: 未使用
	RetryInterval int64          `yaml:"retry_interval" json:"retry_interval"` // 重试间隔（毫秒）  // TODO: 未使用
	Clients       []ClientConfig `yaml:"clients" json:"clients"`               // 目标节点配置列表，会根据该配置生成节点集群
}

// ClientConfig 定义目标节点配置
type ClientConfig struct {
	Name    string `yaml:"name" json:"name"`         // 节点名称
	GRPCURL string `yaml:"grpc_url" json:"grpc_url"` // gRPC 地址
	RPCURL  string `yaml:"rpc_url" json:"rpc_url"`   // RPC 地址
	WSURL   string `yaml:"ws_url" json:"ws_url"`     // WebSocket 地址
}

// EndpointConfig 定义跨链桥端点配置
type EndpointConfig struct {
	Network        string              `yaml:"network" json:"network"`                   // 网络名称
	ContractAddr   string              `yaml:"contract_address" json:"contract_address"` // 合约地址
	ConfirmBlocks  int32               `yaml:"confirm_blocks" json:"confirm_blocks"`     // 确认块数
	MaxWaitingTime int64               `yaml:"max_waiting_time" json:"max_waiting_time"` // 交易最大等待时间（毫秒）
	Signer         SignerConfig        `yaml:"signer" json:"signer"`                     // 签名配置
	MinBalance     string              `yaml:"min_balance" json:"min_balance"`           // 最小余额预留，单位为链上最小单位
	MaxGasPrice    string              `yaml:"max_gas_price" json:"max_gas_price"`       // 最大 Gas 价格，单位为链上最小单位
	FeeCalculator  FeeCalculatorConfig `yaml:"fee_calculator" json:"fee_calculator"`     // 费用计算器类型
}

// RelayConfig 定义跨链桥配置
type RelayConfig struct {
	Name      string         `yaml:"name" json:"name"`             // 跨链桥名称
	GravityId string         `yaml:"gravity_id" json:"gravity_id"` // 跨链桥ID
	Source    EndpointConfig `yaml:"source" json:"source"`         // 源端点配置
	Target    EndpointConfig `yaml:"target" json:"target"`         // 目标端点配置
}

// PostgresConfig 定义 PostgreSQL 数据库配置
type PostgresConfig struct {
	Host         string `yaml:"host" json:"host"`                     // 数据库主机地址
	Port         string `yaml:"port" json:"port"`                     // 数据库端口
	User         string `yaml:"user" json:"user"`                     // 用户名
	Password     string `yaml:"password" json:"password"`             // 密码
	Database     string `yaml:"database" json:"database"`             // 数据库名
	Timeout      int64  `yaml:"timeout" json:"timeout"`               // 连接超时时间（毫秒）
	MaxOpenConns int32  `yaml:"max_open_conns" json:"max_open_conns"` // 最大打开连接数
	MaxIdleConns int32  `yaml:"max_idle_conns" json:"max_idle_conns"` // 最大空闲连接数
}

// TraceConfig 定义链路追踪配置
type TraceConfig struct {
	Host       string  `yaml:"host" json:"host"`               // Jaeger 服务地址
	Enable     bool    `yaml:"enable" json:"enable"`           // 是否启用追踪
	SampleRate float32 `yaml:"sample_rate" json:"sample_rate"` // 采样率
}

type LogConfig struct {
	Level    string `yaml:"level" json:"level"`       // trace, debug, info, warn, error, fatal, panic
	Format   string `yaml:"format" json:"format"`     // json, console, ethereum
	Output   string `yaml:"output" json:"output"`     // stdout, stderr, file
	Filename string `yaml:"filename" json:"filename"` // log file name (when output is file)
}

// ServerConfig 定义服务器总配置
type ServerConfig struct {
	GravityId string          `yaml:"gravity_id" json:"gravity_id"` // 跨链桥ID
	API       APIConfig       `yaml:"api" json:"api"`               // API 服务器配置
	Networks  []NetworkConfig `yaml:"networks" json:"networks"`     // 区块链配置列表
	Relays    []RelayConfig   `yaml:"relays" json:"relays"`         // 中继器配置列表
	Postgres  PostgresConfig  `yaml:"postgres" json:"postgres"`     // PostgreSQL 配置
	Logger    LogConfig       `yaml:"logger" json:"logger"`         // 日志配置
	Trace     TraceConfig     `yaml:"trace" json:"trace"`           // 链路追踪配置
}
