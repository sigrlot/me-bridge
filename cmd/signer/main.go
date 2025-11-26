package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/spf13/cobra"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer/grpc"
	"github.com/st-chain/me-bridge/signer/key"
	"gopkg.in/yaml.v3"
)

// 配置文件路径
var configPath string

func main() {
	rootCmd := &cobra.Command{
		Use:   "signer",
		Short: "ECDSA Signer Service",
		Long:  "A standalone ECDSA signing service",
		Run:   runSignerService,
	}

	// 添加命令行参数
	rootCmd.Flags().StringVar(&configPath, "config", "", "Path to YAML configuration file")
	rootCmd.MarkFlagRequired("config")

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runSignerService(cmd *cobra.Command, args []string) {
	// 读取 YAML 配置文件
	yamlData, err := os.ReadFile(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read config file '%s': %v\n", configPath, err)
		os.Exit(1)
	}

	// 解析并验证配置
	cfg := &SignerConfig{}
	if parseErr := yaml.Unmarshal(yamlData, cfg); parseErr != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse YAML config: %v\n", parseErr)
		os.Exit(1)
	}
	if verifyErr := cfg.Verify(); verifyErr != nil {
		fmt.Fprintf(os.Stderr, "Invalid config: %v\n", verifyErr)
		os.Exit(1)
	}

	// 初始化日志
	logger, err := log.NewLogger(cfg.LogConfig.Level, cfg.LogConfig.Format, cfg.LogConfig.Output, cfg.LogConfig.Filename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	log.SetRootLogger(logger)

	logger.Info("Starting ECDSA Signer Service", map[string]any{
		"network": cfg.APIType,
		"addr":    cfg.APIPath,
	})

	// 从环境变量读取私钥
	privateKey := os.Getenv("SIGNER_PRIVATE_KEY")
	if privateKey == "" {
		logger.Fatal("SIGNER_PRIVATE_KEY environment variable is not set")
	}

	// 创建ECDSA签名器
	signer, err := key.NewECDSASigner(privateKey)
	if err != nil {
		logger.Fatal("Failed to create ECDSA signer", map[string]any{"error": err.Error()})
	}
	defer signer.Close()

	// 创建消息验证器
	verifierBytes, err := hex.DecodeString(cfg.MsgVerifierKey)
	if err != nil {
		logger.Fatal("Invalid hex public key", map[string]any{"error": err.Error()})
	}

	verifierPubkey, err := crypto.UnmarshalPubkey(verifierBytes)
	if err != nil {
		logger.Fatal("Failed to unmarshal public key", map[string]any{"error": err.Error()})
	}

	msgVerifier := key.NewECDSAVerifier(verifierPubkey)
	logger.Info("Using custom verifier key for message verification")

	// 创建交易限制器
	var ethRestrictionFunc grpc.ETHTxRestrictionFunc
	var tronRestrictionFunc grpc.TronTxRestrictionFunc
	var cosmosRestrictionFunc grpc.CosmosTxRestrictionFunc
	var cosethRestrictionFunc grpc.CosethTxRestrictionFunc

	for _, restriction := range cfg.TxRestrictions {
		allowedMethods := make(map[string]bool)
		for _, txType := range restriction.TxTypes {
			allowedMethods[strings.ToLower(txType)] = true
		}

		switch restriction.Network {
		case "bsc":
			ethRestrictionFunc = grpc.CreateETHBridgeRestriction(restriction.ContractAddress, allowedMethods)
		case "tron":
			tronRestrictionFunc = grpc.CreateTronBridgeRestriction(restriction.ContractAddress, allowedMethods)
		case "meta":
			cosmosRestrictionFunc = grpc.CreateCosmosBridgeRestriction(allowedMethods)
			cosethRestrictionFunc = grpc.CreateCosethBridgeRestriction(allowedMethods)
		default:
			logger.Fatal("Unsupported network in tx_restrictions", map[string]any{"network": restriction.Network})
		}
	}

	txRestriction := grpc.TxRestriction{
		ETHTxRestrictionFunc:    ethRestrictionFunc,
		TronTxRestrictionFunc:   tronRestrictionFunc,
		CosmosTxRestrictionFunc: cosmosRestrictionFunc,
		CosethTxRestrictionFunc: cosethRestrictionFunc,
	}

	// 打印地址信息
	logger.Info("Signer initialized", map[string]any{
		"eth_address":    signer.EthAddress().Hex(),
		"tron_address":   signer.TronAddress().String(),
		"cosmos_address": signer.CosmosAddress().String(),
		"coseth_addrss":  signer.CosethAddress().String(),
	})

	// 创建 gRPC 服务器
	server, err := grpc.NewServer(cfg.APIType, cfg.APIPath, signer, msgVerifier, txRestriction)
	if err != nil {
		logger.Fatal("Failed to create gRPC server", map[string]any{"error": err.Error()})
	}
	defer server.Stop()

	// 启动服务器
	if err := server.Start(); err != nil {
		logger.Fatal("Failed to start gRPC server", map[string]any{"error": err.Error()})
	}

	logger.Info("Signer service started successfully", map[string]any{"network": cfg.APIType, "addr": cfg.APIPath})

	// 等待中断信号
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	logger.Info("Shutting down signer service...")
}
