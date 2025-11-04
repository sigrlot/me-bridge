package action

import (
	"context"
	"fmt"
	"math/big"
	"os"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/log"
	"github.com/urfave/cli/v2"
	"gopkg.in/yaml.v3"
)

// StartAction 处理 start 命令
func StartAction(ctx *cli.Context) error {
	configPath := ctx.String("config")

	// 读取 YAML 配置文件
	yamlData, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read config file '%s': %w", configPath, err)
	}

	var serverConfig *config.ServerConfig
	if err := yaml.Unmarshal(yamlData, &serverConfig); err != nil {
		return fmt.Errorf("failed to parse YAML config: %w", err)
	}

	// Initialize logger with config from file if available
	if serverConfig.Logger.Level != "" {
		cfg := &serverConfig.Logger
		logger, err := log.NewLogger(cfg.Level, cfg.Format, cfg.Output, cfg.Filename)
		if err != nil {
			return fmt.Errorf("failed to initialize logger: %w", err)
		}
		log.SetRootLogger(logger)
	}

	log.Info("Configuration %s loaded successfully", map[string]interface{}{
		"config": configPath,
	})

	// 创建服务器
	srv := config.NewServerWithConfig(serverConfig)
	log.Info("Starting me-bridge server...", map[string]interface{}{
		"bridges": len(serverConfig.Relays),
	})

	// 准备起始高度配置
	// TODO: 从配置文件或数据库加载每个桥的起始高度
	heights := make(map[string][2]*big.Int)
	for _, relayConfig := range serverConfig.Relays {
		// 默认从区块 0 开始，实际应该从配置文件或状态文件读取
		heights[relayConfig.Name] = [2]*big.Int{big.NewInt(0), big.NewInt(0)}
	}

	// 创建 context
	serverCtx := context.Background()

	// 启动服务器
	if err := srv.Start(serverCtx, heights); err != nil {
		return fmt.Errorf("failed to start server: %w", err)
	}
	log.Info("me-bridge server started successfully", map[string]interface{}{
		"bridges": len(serverConfig.Relays),
	})

	// TODO: 添加优雅停机逻辑
	select {}
}
