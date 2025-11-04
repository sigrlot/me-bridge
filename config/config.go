package config

// ServerConfig 定义服务器总配置
type ServerConfig struct {
	API      APIConfig      `yaml:"api" json:"api"`           // API 服务器配置(当前未使用)
	Relay    RelayConfig    `yaml:"relays" json:"relays"`     // 中继器配置列表
	Postgres PostgresConfig `yaml:"postgres" json:"postgres"` // PostgreSQL 配置
	Logger   LogConfig      `yaml:"logger" json:"logger"`     // 日志配置
	Trace    TraceConfig    `yaml:"trace" json:"trace"`       // 链路追踪配置(当前未使用)
}

// Verify 验证服务器配置
func (c *ServerConfig) Verify() bool {
	return c.Relay.Verify() && c.Postgres.Verify() && c.Logger.Verify()
}

// APIConfig 定义 API 服务器配置
type APIConfig struct {
	IP      string `yaml:"ip" json:"ip"`           // 服务器IP地址
	Port    uint32 `yaml:"port" json:"port"`       // 服务器端口
	Timeout uint32 `yaml:"timeout" json:"timeout"` // 超时时间（秒），默认值：30
}

// Verify 验证 API 配置
func (c *APIConfig) Verify() bool {
	if c.Port == 0 || c.Port > 65535 {
		return false
	}
	return true
}

// RelayConfig 定义跨链桥配置
type RelayConfig struct {
	Name      string         `yaml:"name" json:"name"`             // 跨链桥名称
	GravityId string         `yaml:"gravity_id" json:"gravity_id"` // 跨链桥ID
	Source    EndpointConfig `yaml:"source" json:"source"`         // 源端点配置
	Target    EndpointConfig `yaml:"target" json:"target"`         // 目标端点配置
}

// Verify 验证中继器配置
func (c *RelayConfig) Verify() bool {
	if c.Name == "" || c.GravityId == "" {
		return false
	}
	return c.Source.Verify() && c.Target.Verify()
}

// EndpointConfig 定义跨链桥端点配置
type EndpointConfig struct {
	Type          string              `yaml:"type" json:"type"`                         // 类型，支持 "source", "target"
	Network       string              `yaml:"network" json:"network"`                   // 链名称，如 "ethereum", "bsc", "tron"  // 需要保持和链上一致
	ChainID       string              `yaml:"chain_id" json:"chain_id"`                 // 链 ID
	ContractAddr  string              `yaml:"contract_address" json:"contract_address"` // 合约地址
	ParseConfig   ParseConfig         `yaml:"parse_config" json:"parse_config"`         // 解析配置
	MaxHeightLag  uint64              `yaml:"max_height_lag" json:"max_height_lag"`     // 最大区块落后高度(用于节点自检报警)，默认值：20
	MinBalance    string              `yaml:"min_balance" json:"min_balance"`           // 最小余额预留，单位为链上最小单位，默认值：0（不检查）
	MaxGasPrice   string              `yaml:"max_gas_price" json:"max_gas_price"`       // 最大 Gas 价格，单位为链上最小单位，默认值：0（不检查）
	MaxTxWaitTime uint64              `yaml:"max_tx_wait_time" json:"max_tx_wait_time"` // 最大交易等待上链时间（秒），默认值：60
	Signer        SignerConfig        `yaml:"signer" json:"signer"`                     // 签名配置
	FeeCalculator FeeCalculatorConfig `yaml:"fee_calculator" json:"fee_calculator"`     // 费用计算器类型

	Clients []ClientConfig `yaml:"clients" json:"clients"` // 目标节点配置列表，会根据该配置生成节点集群
	Timeout int64          `yaml:"timeout" json:"timeout"` // 连接超时时间（秒），默认值：30
}

// Verify 验证端点配置
func (c *EndpointConfig) Verify() bool {
	if c.Type == "" || c.Network == "" || c.ChainID == "" || c.ContractAddr == "" {
		return false
	}
	if !c.ParseConfig.Verify() || !c.Signer.Verify() || !c.FeeCalculator.Verify() {
		return false
	}
	if len(c.Clients) == 0 {
		return false
	}
	for _, client := range c.Clients {
		if !client.Verify() {
			return false
		}
	}
	return true
}

type ParseConfig struct {
	FromHeight    uint64 `yaml:"from_height" json:"from_height"`       // 起始监听高度
	ToHeight      uint64 `yaml:"to_height" json:"to_height"`           // 结束监听高度，默认值：0（持续监听）  // 当前未使用
	ConfirmBlocks uint32 `yaml:"confirm_blocks" json:"confirm_blocks"` // 确认块数，默认值：0（交易需要等待一定区块后才会被认为具有确定性）
	ParseMode     string `yaml:"parse_mode" json:"parse_mode"`         // 解析模式，支持 "store_only", "execute"  // 当前未使用
}

// Verify 验证解析配置
func (c *ParseConfig) Verify() bool {
	if c.ToHeight > 0 && c.ToHeight < c.FromHeight {
		return false
	}
	if c.ParseMode != "store_only" && c.ParseMode != "execute" {
		return false
	}
	return true
}

// ClientConfig 定义目标节点配置
type ClientConfig struct {
	Name    string `yaml:"name" json:"name"`         // 节点名称
	GRPCURL string `yaml:"grpc_url" json:"grpc_url"` // gRPC 地址
	RPCURL  string `yaml:"rpc_url" json:"rpc_url"`   // RPC 地址
	WSURL   string `yaml:"ws_url" json:"ws_url"`     // WebSocket 地址  // 当前未使用
}

// Verify 验证客户端配置
func (c *ClientConfig) Verify() bool {
	if c.Name == "" {
		return false
	}
	// 至少需要一个连接方式
	return c.GRPCURL != "" || c.RPCURL != "" || c.WSURL != ""
}

// SignerConfig 定义签名器配置
type SignerConfig struct {
	Type       string `yaml:"type" json:"type"`               // 签名器类型，支持："ipc", "local"
	SocketPath string `yaml:"socket_path" json:"socket_path"` // IPC 套接字路径（仅当 Type 为 "ipc" 时使用）
}

// Verify 验证签名器配置
func (c *SignerConfig) Verify() bool {
	if c.Type != "ipc" && c.Type != "local" {
		return false
	}
	if c.Type == "ipc" && c.SocketPath == "" {
		return false
	}
	return true
}

type FeeCalculatorConfig struct {
	Type   string `yaml:"type" json:"type"`     // 费用计算器类型，支持："fixed"
	Config any    `yaml:"config" json:"config"` // 具体费用计算器配置
}

// Verify 验证费用计算器配置
func (c *FeeCalculatorConfig) Verify() bool {
	return c.Type != ""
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
func (c *PostgresConfig) Verify() bool {
	if c.Host == "" || c.Port == "" || c.User == "" || c.Database == "" {
		return false
	}
	if c.MaxIdleConns > c.MaxOpenConns {
		return false
	}
	return true
}

// TraceConfig 定义链路追踪配置
type TraceConfig struct {
	Host       string  `yaml:"host" json:"host"`               // Jaeger 服务地址
	Enable     bool    `yaml:"enable" json:"enable"`           // 是否启用追踪
	SampleRate float32 `yaml:"sample_rate" json:"sample_rate"` // 采样率，默认值：0.1
}

// Verify 验证追踪配置
func (c *TraceConfig) Verify() bool {
	if c.Enable && c.Host == "" {
		return false
	}
	if c.SampleRate < 0 || c.SampleRate > 1 {
		return false
	}
	return true
}

type LogConfig struct {
	Level    string `yaml:"level" json:"level"`       // trace, debug, info, warn, error, fatal, panic
	Format   string `yaml:"format" json:"format"`     // json, console, ethereum
	Output   string `yaml:"output" json:"output"`     // stdout, stderr, file
	Filename string `yaml:"filename" json:"filename"` // log file name (when output is file)
}

// Verify 验证日志配置
func (c *LogConfig) Verify() bool {
	validLevels := map[string]bool{
		"trace": true, "debug": true, "info": true, "warn": true,
		"error": true, "fatal": true, "panic": true,
	}
	if !validLevels[c.Level] {
		return false
	}
	validFormats := map[string]bool{"json": true, "console": true, "ethereum": true}
	if !validFormats[c.Format] {
		return false
	}
	validOutputs := map[string]bool{"stdout": true, "stderr": true, "file": true}
	if !validOutputs[c.Output] {
		return false
	}
	if c.Output == "file" && c.Filename == "" {
		return false
	}
	return true
}
