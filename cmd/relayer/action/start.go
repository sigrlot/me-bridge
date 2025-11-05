package action

import (
	"context"
	"fmt"
	"os"

	"github.com/st-chain/me-bridge/cmd/relayer/builder"
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/db"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/oracle/price"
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

	// 解析并验证配置
	var serverConfig *config.ServerConfig
	if err := yaml.Unmarshal(yamlData, &serverConfig); err != nil {
		return fmt.Errorf("failed to parse YAML config: %w", err)
	}
	if err := serverConfig.Verify(); err != nil {
		return fmt.Errorf("invalid server config: %w", err)
	}
	fmt.Printf("Load and verify config file %s successfully \n", configPath)

	// 初始化日志
	cfg := &serverConfig.Logger
	logger, err := log.NewLogger(cfg.Level, cfg.Format, cfg.Output, cfg.Filename)
	if err != nil {
		return fmt.Errorf("failed to initialize logger: %w", err)
	}
	log.SetRootLogger(logger)
	log.Info("init root logger successfully", map[string]interface{}{
		"level":    cfg.Level,
		"format":   cfg.Format,
		"output":   cfg.Output,
		"filename": cfg.Filename,
	})

	// 初始化数据库
	gormDB, err := builder.NewDBFromConfig(serverConfig.Postgres)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	db.SetRootDB(gormDB)
	log.Info("init root database successfully", map[string]interface{}{
		"host":     serverConfig.Postgres.Host,
		"port":     serverConfig.Postgres.Port,
		"user":     serverConfig.Postgres.User,
		"database": serverConfig.Postgres.Database,
	})

	// 初始化价格预言机
	priceOracle, err := builder.NewPriceOracleFromConfig(serverConfig.Oracle)
	if err != nil {
		return err
	}
	price.SetRootOracle(priceOracle)
	log.Info("init root price oracle successfully", map[string]interface{}{
		"exchanges":       serverConfig.Oracle.Exchanges,
		"update_interval": serverConfig.Oracle.UpdateInterval,
	})

	// 创建中继服务
	relayer, err := builder.NewRelayWithConfig(serverConfig.Relay)
	if err != nil {
		return fmt.Errorf("failed to create relayer: %w", err)
	}
	log.Info("starting me-bridge relayer...", map[string]interface{}{
		"relayer_name": relayer.Name(),
	})

	// 启动中继服务
	if err := relayer.Start(context.Background()); err != nil {
		return fmt.Errorf("failed to start relayer: %w", err)
	}
	log.Info("me-bridge relayer started successfully", map[string]interface{}{
		"relayer_name": relayer.Name(),
	})

	return nil
}
