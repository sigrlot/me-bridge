package config

import (
	"testing"
)

// TestServerConfig_Verify 测试服务器配置验证
func TestServerConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  ServerConfig
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid config",
			config: ServerConfig{
				Relay: &RelayConfig{
					Name:      "test-bridge",
					GravityId: "test-gravity-id",
					Tokens: []TokenConfig{
						{
							Symbol:  "ETH",
							Decimal: 18,
						},
					},
					Source: &EndpointConfig{
						Type:         "source",
						Network:      "ethereum",
						ChainID:      "1",
						ContractAddr: "0x1234567890123456789012345678901234567890",
						Parse: &ParseConfig{
							FromHeight: 0,
							ParseMode:  "execute",
						},
						Signer: &SignerConfig{
							Type: "local",
						},
						FeeCalculator: &FeeCalculatorConfig{
							FixedFee: "1000000",
						},
						Clients: []*ClientConfig{
							{
								Name:   "test-client",
								RPCURL: "http://localhost:8545",
							},
						},
					},
					Target: &EndpointConfig{
						Type:         "target",
						Network:      "bsc",
						ChainID:      "56",
						ContractAddr: "0x0987654321098765432109876543210987654321",
						Parse: &ParseConfig{
							FromHeight: 0,
							ParseMode:  "execute",
						},
						Signer: &SignerConfig{
							Type: "local",
						},
						FeeCalculator: &FeeCalculatorConfig{
							FixedFee: "500000",
						},
						Clients: []*ClientConfig{
							{
								Name:   "test-client",
								RPCURL: "http://localhost:8546",
							},
						},
					},
				},
				Oracle: &PriceOracleConfig{
					Exchanges: []*ExchangeConfig{
						{
							Name:   "binance",
							Weight: 1.0,
						},
					},
				},
				Postgres: &PostgresConfig{
					Host:     "localhost",
					Port:     "5432",
					User:     "test",
					Password: "test",
					Database: "test_db",
				},
				Logger: &LogConfig{
					Level:  "info",
					Format: "json",
					Output: "stdout",
				},
			},
			wantErr: false,
		},
		{
			name: "invalid relay config",
			config: ServerConfig{
				Relay: &RelayConfig{
					Name: "",
				},
				Oracle: &PriceOracleConfig{
					Exchanges: []*ExchangeConfig{
						{
							Name:   "binance",
							Weight: 1.0,
						},
					},
				},
				Postgres: &PostgresConfig{
					Host:     "localhost",
					Port:     "5432",
					User:     "test",
					Password: "test",
					Database: "test_db",
				},
				Logger: &LogConfig{
					Level:  "info",
					Format: "json",
					Output: "stdout",
				},
			},
			wantErr: true,
			errMsg:  "relay config error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("ServerConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestAPIConfig_Verify 测试 API 配置验证
func TestAPIConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *APIConfig
		wantErr bool
	}{
		{
			name: "valid port",
			config: &APIConfig{
				IP:      "127.0.0.1",
				Port:    8080,
				Timeout: 30,
			},
			wantErr: false,
		},
		{
			name: "port is zero",
			config: &APIConfig{
				IP:   "127.0.0.1",
				Port: 0,
			},
			wantErr: true,
		},
		{
			name: "port exceeds limit",
			config: &APIConfig{
				IP:   "127.0.0.1",
				Port: 70000,
			},
			wantErr: true,
		},
		{
			name: "valid max port",
			config: &APIConfig{
				IP:   "127.0.0.1",
				Port: 65535,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("APIConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestRelayConfig_Verify 测试中继器配置验证
func TestRelayConfig_Verify(t *testing.T) {
	validEndpoint := &EndpointConfig{
		Type:         "source",
		Network:      "ethereum",
		ChainID:      "1",
		ContractAddr: "0x1234567890123456789012345678901234567890",
		Parse: &ParseConfig{
			FromHeight: 0,
			ParseMode:  "execute",
		},
		Signer: &SignerConfig{
			Type: "local",
		},
		FeeCalculator: &FeeCalculatorConfig{
			FixedFee: "1000000",
		},
		Clients: []*ClientConfig{
			{
				Name:   "test-client",
				RPCURL: "http://localhost:8545",
			},
		},
	}

	tests := []struct {
		name    string
		config  *RelayConfig
		wantErr bool
	}{
		{
			name: "valid config",
			config: &RelayConfig{
				Name:      "test-bridge",
				GravityId: "test-gravity-id",
				Tokens: []TokenConfig{
					{
						Symbol:  "ETH",
						Decimal: 18,
					},
				},
				Source: validEndpoint,
				Target: validEndpoint,
			},
			wantErr: false,
		},
		{
			name: "empty name",
			config: &RelayConfig{
				Name:      "",
				GravityId: "test-gravity-id",
				Source:    validEndpoint,
				Target:    validEndpoint,
			},
			wantErr: true,
		},
		{
			name: "empty gravity_id",
			config: &RelayConfig{
				Name:      "test-bridge",
				GravityId: "",
				Source:    validEndpoint,
				Target:    validEndpoint,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&RelayConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestTokenConfig_Verify 测试代币配置验证
func TestTokenConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *TokenConfig
		wantErr bool
	}{
		{
			name: "valid config with address",
			config: &TokenConfig{
				Symbol:  "USDT",
				Decimal: 6,
				Address: "0xB8c77482e45F1F44dE1745F52C74426C631bDD52",
			},
			wantErr: false,
		},
		{
			name: "empty symbol",
			config: &TokenConfig{
				Symbol:  "",
				Decimal: 6,
			},
			wantErr: true,
		},
		{
			name: "zero decimals",
			config: &TokenConfig{
				Symbol:  "USDT",
				Decimal: 0,
			},
			wantErr: true,
		},
		{
			name: "empty symbol and zero decimals",
			config: &TokenConfig{
				Symbol:  "",
				Decimal: 0,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("TokenConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestEndpointConfig_Verify 测试端点配置验证
func TestEndpointConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *EndpointConfig
		wantErr bool
	}{
		{
			name: "valid config",
			config: &EndpointConfig{
				Type:         "source",
				Network:      "ethereum",
				ChainID:      "1",
				ContractAddr: "0x1234567890123456789012345678901234567890",
				Parse: &ParseConfig{
					FromHeight: 0,
					ParseMode:  "execute",
				},
				Signer: &SignerConfig{
					Type: "local",
				},
				FeeCalculator: &FeeCalculatorConfig{
					FixedFee: "1000000",
				},
				Clients: []*ClientConfig{
					{
						Name:   "test-client",
						RPCURL: "http://localhost:8545",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "empty type",
			config: &EndpointConfig{
				Type:         "",
				Network:      "ethereum",
				ChainID:      "1",
				ContractAddr: "0x1234567890123456789012345678901234567890",
				Parse: &ParseConfig{
					FromHeight: 0,
					ParseMode:  "execute",
				},
				Signer: &SignerConfig{
					Type: "local",
				},
				FeeCalculator: &FeeCalculatorConfig{
					FixedFee: "1000000",
				},
				Clients: []*ClientConfig{
					{
						Name:   "test-client",
						RPCURL: "http://localhost:8545",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "empty network",
			config: &EndpointConfig{
				Type:         "source",
				Network:      "",
				ChainID:      "1",
				ContractAddr: "0x1234567890123456789012345678901234567890",
				Parse: &ParseConfig{
					FromHeight: 0,
					ParseMode:  "execute",
				},
				Signer: &SignerConfig{
					Type: "local",
				},
				FeeCalculator: &FeeCalculatorConfig{
					FixedFee: "1000000",
				},
				Clients: []*ClientConfig{
					{
						Name:   "test-client",
						RPCURL: "http://localhost:8545",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "empty chain_id",
			config: &EndpointConfig{
				Type:         "source",
				Network:      "ethereum",
				ChainID:      "",
				ContractAddr: "0x1234567890123456789012345678901234567890",
				Parse: &ParseConfig{
					FromHeight: 0,
					ParseMode:  "execute",
				},
				Signer: &SignerConfig{
					Type: "local",
				},
				FeeCalculator: &FeeCalculatorConfig{
					FixedFee: "1000000",
				},
				Clients: []*ClientConfig{
					{
						Name:   "test-client",
						RPCURL: "http://localhost:8545",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "empty contract address",
			config: &EndpointConfig{
				Type:         "source",
				Network:      "ethereum",
				ChainID:      "1",
				ContractAddr: "",
				Parse: &ParseConfig{
					FromHeight: 0,
					ParseMode:  "execute",
				},
				Signer: &SignerConfig{
					Type: "local",
				},
				FeeCalculator: &FeeCalculatorConfig{
					FixedFee: "1000000",
				},
				Clients: []*ClientConfig{
					{
						Name:   "test-client",
						RPCURL: "http://localhost:8545",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "empty clients",
			config: &EndpointConfig{
				Type:         "source",
				Network:      "ethereum",
				ChainID:      "1",
				ContractAddr: "0x1234567890123456789012345678901234567890",
				Parse: &ParseConfig{
					FromHeight: 0,
					ParseMode:  "execute",
				},
				Signer: &SignerConfig{
					Type: "local",
				},
				FeeCalculator: &FeeCalculatorConfig{
					FixedFee: "1000000",
				},
				Clients: []*ClientConfig{},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&EndpointConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestParseConfig_Verify 测试解析配置验证
func TestParseConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *ParseConfig
		wantErr bool
	}{
		{
			name: "valid config with execute mode",
			config: &ParseConfig{
				FromHeight:    100,
				ToHeight:      200,
				ConfirmBlocks: 12,
				ParseMode:     "execute",
			},
			wantErr: false,
		},
		{
			name: "valid config with store_only mode",
			config: &ParseConfig{
				FromHeight:    0,
				ToHeight:      0,
				ConfirmBlocks: 0,
				ParseMode:     "store_only",
			},
			wantErr: false,
		},
		{
			name: "to_height less than from_height",
			config: &ParseConfig{
				FromHeight:    200,
				ToHeight:      100,
				ConfirmBlocks: 12,
				ParseMode:     "execute",
			},
			wantErr: true,
		},
		{
			name: "invalid parse mode",
			config: &ParseConfig{
				FromHeight:    0,
				ToHeight:      0,
				ConfirmBlocks: 0,
				ParseMode:     "invalid_mode",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&ParseConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestClientConfig_Verify 测试客户端配置验证
func TestClientConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *ClientConfig
		wantErr bool
	}{
		{
			name: "valid with rpc_url",
			config: &ClientConfig{
				Name:   "test-client",
				RPCURL: "http://localhost:8545",
			},
			wantErr: false,
		},
		{
			name: "valid with grpc_url",
			config: &ClientConfig{
				Name:    "test-client",
				GRPCURL: "localhost:9090",
			},
			wantErr: false,
		},
		{
			name: "valid with ws_url",
			config: &ClientConfig{
				Name:  "test-client",
				WSURL: "ws://localhost:8546",
			},
			wantErr: false,
		},
		{
			name: "valid with all urls",
			config: &ClientConfig{
				Name:    "test-client",
				GRPCURL: "localhost:9090",
				RPCURL:  "http://localhost:8545",
				WSURL:   "ws://localhost:8546",
			},
			wantErr: false,
		},
		{
			name: "empty name",
			config: &ClientConfig{
				Name:   "",
				RPCURL: "http://localhost:8545",
			},
			wantErr: true,
		},
		{
			name: "no connection urls",
			config: &ClientConfig{
				Name:    "test-client",
				GRPCURL: "",
				RPCURL:  "",
				WSURL:   "",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&ClientConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestSignerConfig_Verify 测试签名器配置验证
func TestSignerConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *SignerConfig
		wantErr bool
	}{
		{
			name: "valid local signer",
			config: &SignerConfig{
				Type: "local",
			},
			wantErr: false,
		},
		{
			name: "valid ipc signer",
			config: &SignerConfig{
				Type:       "ipc",
				SocketPath: "/var/run/signer/signer.sock",
			},
			wantErr: false,
		},
		{
			name: "invalid signer type",
			config: &SignerConfig{
				Type: "invalid",
			},
			wantErr: true,
		},
		{
			name: "ipc signer without socket path",
			config: &SignerConfig{
				Type:       "ipc",
				SocketPath: "",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&SignerConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestFeeCalculatorConfig_Verify 测试费用计算器配置验证
func TestFeeCalculatorConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *FeeCalculatorConfig
		wantErr bool
	}{
		{
			name: "valid with fixed_fee",
			config: &FeeCalculatorConfig{
				FixedFee: "1000000",
			},
			wantErr: false,
		},
		{
			name: "valid with percentage_pay",
			config: &FeeCalculatorConfig{
				PercentagePay: "0.01",
			},
			wantErr: false,
		},
		{
			name: "valid with min_fee",
			config: &FeeCalculatorConfig{
				MinFee: "100000",
			},
			wantErr: false,
		},
		{
			name: "valid with max_fee",
			config: &FeeCalculatorConfig{
				MaxFee: "10000000",
			},
			wantErr: false,
		},
		{
			name: "valid with all fields",
			config: &FeeCalculatorConfig{
				FixedFee:      "1000000",
				PercentagePay: "0.01",
				MinFee:        "100000",
				MaxFee:        "10000000",
			},
			wantErr: false,
		},
		{
			name:    "empty config",
			config:  &FeeCalculatorConfig{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&FeeCalculatorConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestPriceOracleConfig_Verify 测试价格预言机配置验证
func TestPriceOracleConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *PriceOracleConfig
		wantErr bool
	}{
		{
			name: "valid config",
			config: &PriceOracleConfig{
				Exchanges: []*ExchangeConfig{
					{
						Name:   "binance",
						Weight: 1.0,
					},
				},
				UpdateInterval:   60,
				PriceAge:         300,
				MinSources:       1,
				OutlierThreshold: 0.3,
				UpdateDamping:    0.1,
			},
			wantErr: false,
		},
		{
			name: "valid with multiple exchanges",
			config: &PriceOracleConfig{
				Exchanges: []*ExchangeConfig{
					{
						Name:   "binance",
						Weight: 1.5,
					},
					{
						Name:   "huobi",
						Weight: 1.0,
					},
					{
						Name:   "okx",
						Weight: 0.8,
					},
				},
				OutlierThreshold: 0.5,
				UpdateDamping:    0.2,
			},
			wantErr: false,
		},
		{
			name: "empty exchanges",
			config: &PriceOracleConfig{
				Exchanges: []*ExchangeConfig{},
			},
			wantErr: true,
		},
		{
			name: "invalid outlier threshold - negative",
			config: &PriceOracleConfig{
				Exchanges: []*ExchangeConfig{
					{
						Name:   "binance",
						Weight: 1.0,
					},
				},
				OutlierThreshold: -0.1,
			},
			wantErr: true,
		},
		{
			name: "invalid outlier threshold - greater than 1",
			config: &PriceOracleConfig{
				Exchanges: []*ExchangeConfig{
					{
						Name:   "binance",
						Weight: 1.0,
					},
				},
				OutlierThreshold: 1.5,
			},
			wantErr: true,
		},
		{
			name: "invalid update damping - negative",
			config: &PriceOracleConfig{
				Exchanges: []*ExchangeConfig{
					{
						Name:   "binance",
						Weight: 1.0,
					},
				},
				UpdateDamping: -0.1,
			},
			wantErr: true,
		},
		{
			name: "invalid update damping - greater than 1",
			config: &PriceOracleConfig{
				Exchanges: []*ExchangeConfig{
					{
						Name:   "binance",
						Weight: 1.0,
					},
				},
				UpdateDamping: 1.2,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&PriceOracleConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestExchangeConfig_Verify 测试交易所配置验证
func TestExchangeConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *ExchangeConfig
		wantErr bool
	}{
		{
			name: "valid binance",
			config: &ExchangeConfig{
				Name:   "binance",
				Weight: 1.0,
			},
			wantErr: false,
		},
		{
			name: "valid huobi",
			config: &ExchangeConfig{
				Name:   "huobi",
				Weight: 1.5,
			},
			wantErr: false,
		},
		{
			name: "valid okx",
			config: &ExchangeConfig{
				Name:   "okx",
				Weight: 0.8,
			},
			wantErr: false,
		},
		{
			name: "empty name",
			config: &ExchangeConfig{
				Name:   "",
				Weight: 1.0,
			},
			wantErr: true,
		},
		{
			name: "invalid exchange name",
			config: &ExchangeConfig{
				Name:   "invalid_exchange",
				Weight: 1.0,
			},
			wantErr: true,
		},
		{
			name: "zero weight",
			config: &ExchangeConfig{
				Name:   "binance",
				Weight: 0,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("ExchangeConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestPostgresConfig_Verify 测试 PostgreSQL 配置验证
func TestPostgresConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *PostgresConfig
		wantErr bool
	}{
		{
			name: "valid config",
			config: &PostgresConfig{
				Host:         "localhost",
				Port:         "5432",
				User:         "test_user",
				Password:     "test_password",
				Database:     "test_db",
				Timeout:      30,
				MaxOpenConns: 100,
				MaxIdleConns: 10,
			},
			wantErr: false,
		},
		{
			name: "empty host",
			config: &PostgresConfig{
				Host:     "",
				Port:     "5432",
				User:     "test_user",
				Database: "test_db",
			},
			wantErr: true,
		},
		{
			name: "empty port",
			config: &PostgresConfig{
				Host:     "localhost",
				Port:     "",
				User:     "test_user",
				Database: "test_db",
			},
			wantErr: true,
		},
		{
			name: "empty user",
			config: &PostgresConfig{
				Host:     "localhost",
				Port:     "5432",
				User:     "",
				Database: "test_db",
			},
			wantErr: true,
		},
		{
			name: "empty database",
			config: &PostgresConfig{
				Host:     "localhost",
				Port:     "5432",
				User:     "test_user",
				Database: "",
			},
			wantErr: true,
		},
		{
			name: "max_idle_conns greater than max_open_conns",
			config: &PostgresConfig{
				Host:         "localhost",
				Port:         "5432",
				User:         "test_user",
				Database:     "test_db",
				MaxOpenConns: 10,
				MaxIdleConns: 20,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&PostgresConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestTraceConfig_Verify 测试链路追踪配置验证
func TestTraceConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *TraceConfig
		wantErr bool
	}{
		{
			name: "valid config with trace enabled",
			config: &TraceConfig{
				Host:       "localhost:14268",
				Enable:     true,
				SampleRate: 0.1,
			},
			wantErr: false,
		},
		{
			name: "valid config with trace disabled",
			config: &TraceConfig{
				Host:       "",
				Enable:     false,
				SampleRate: 0.5,
			},
			wantErr: false,
		},
		{
			name: "trace enabled without host",
			config: &TraceConfig{
				Host:       "",
				Enable:     true,
				SampleRate: 0.1,
			},
			wantErr: true,
		},
		{
			name: "invalid sample rate - negative",
			config: &TraceConfig{
				Host:       "localhost:14268",
				Enable:     true,
				SampleRate: -0.1,
			},
			wantErr: true,
		},
		{
			name: "invalid sample rate - greater than 1",
			config: &TraceConfig{
				Host:       "localhost:14268",
				Enable:     true,
				SampleRate: 1.5,
			},
			wantErr: true,
		},
		{
			name: "valid sample rate boundaries - 0",
			config: &TraceConfig{
				Host:       "localhost:14268",
				Enable:     false,
				SampleRate: 0,
			},
			wantErr: false,
		},
		{
			name: "valid sample rate boundaries - 1",
			config: &TraceConfig{
				Host:       "localhost:14268",
				Enable:     false,
				SampleRate: 1,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("TraceConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestLogConfig_Verify 测试日志配置验证
func TestLogConfig_Verify(t *testing.T) {
	tests := []struct {
		name    string
		config  *LogConfig
		wantErr bool
	}{
		{
			name: "valid config with stdout",
			config: &LogConfig{
				Level:  "info",
				Format: "json",
				Output: "stdout",
			},
			wantErr: false,
		},
		{
			name: "valid config with file output",
			config: &LogConfig{
				Level:    "debug",
				Format:   "console",
				Output:   "file",
				Filename: "/var/log/bridge.log",
			},
			wantErr: false,
		},
		{
			name: "valid all log levels",
			config: &LogConfig{
				Level:  "trace",
				Format: "json",
				Output: "stdout",
			},
			wantErr: false,
		},
		{
			name: "valid ethereum format",
			config: &LogConfig{
				Level:  "info",
				Format: "ethereum",
				Output: "stderr",
			},
			wantErr: false,
		},
		{
			name: "invalid log level",
			config: &LogConfig{
				Level:  "invalid",
				Format: "json",
				Output: "stdout",
			},
			wantErr: true,
		},
		{
			name: "invalid log format",
			config: &LogConfig{
				Level:  "info",
				Format: "invalid",
				Output: "stdout",
			},
			wantErr: true,
		},
		{
			name: "invalid log output",
			config: &LogConfig{
				Level:  "info",
				Format: "json",
				Output: "invalid",
			},
			wantErr: true,
		},
		{
			name: "file output without filename",
			config: &LogConfig{
				Level:    "info",
				Format:   "json",
				Output:   "file",
				Filename: "",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Verify()
			if (err != nil) != tt.wantErr {
				t.Errorf("&LogConfig.Verify() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
