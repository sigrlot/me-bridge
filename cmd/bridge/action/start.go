package action

import (
	"fmt"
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
	if serverConfig.Logger != nil {
		cfg := serverConfig.Logger
		logger, err := log.NewLogger(cfg.Level, cfg.Format, cfg.Output, cfg.Filename)
		if err != nil {
			return fmt.Errorf("failed to initialize logger: %w", err)
		}
		log.SetRootLogger(logger)
	}

	log.Info("Configuration %s loaded successfully", map[string]interface{}{
		"config": configPath,
	})

	// 创建并启动服务器
	srv := config.NewServerWithConfig(serverConfig)
	log.Info("Starting me-bridge server...", map[string]interface{}{
		"server": srv,
	})

	if err := srv.Start(); err != nil {
		return fmt.Errorf("failed to start server: %w", err)
	}
	log.Info("me-bridge server started successfully", map[string]interface{}{
		"server": srv,
	})

	return nil
}
