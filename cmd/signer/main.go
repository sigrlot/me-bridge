package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer/ipc"
	"github.com/st-chain/me-bridge/signer/key"
)

var (
	// 命令行参数
	socketPath string
	logLevel   string
	logFormat  string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "signer",
		Short: "ECDSA Signer Service",
		Long:  "A standalone ECDSA signing service that provides IPC interface for signing operations",
		Run:   runSignerService,
	}

	// 添加命令行参数
	rootCmd.Flags().StringVar(&socketPath, "socket-path", "/tmp/signer.sock", "Unix socket path for IPC")
	rootCmd.Flags().StringVar(&logLevel, "log-level", "info", "Log level (trace, debug, info, warn, error)")
	rootCmd.Flags().StringVar(&logFormat, "log-format", "console", "Log format (json, console, ethereum)")

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runSignerService(cmd *cobra.Command, args []string) {
	// 初始化日志
	logger, err := log.NewLogger(logLevel, logFormat, "stdout", "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	log.SetRootLogger(logger)

	logger.Info("Starting ECDSA Signer Service", map[string]any{
		"socket_path": socketPath,
		"log_level":   logLevel,
	})

	// 从环境变量读取私钥
	privateKey := os.Getenv("SIGNER_PRIVATE_KEY")
	if privateKey == "" {
		logger.Fatal("SIGNER_PRIVATE_KEY environment variable is not set")
	}

	// 创建 ECDSA 签名器
	signer, err := key.NewECDSASigner(privateKey)
	if err != nil {
		logger.Fatal("Failed to create ECDSA signer", map[string]any{"error": err.Error()})
	}
	defer signer.Close()

	// 打印地址信息
	logger.Info("Signer initialized", map[string]any{
		"eth_address":    signer.EthAddress().Hex(),
		"tron_address":   signer.TronAddress().String(),
		"cosmos_address": signer.CosmosAddress().String(),
		"coseth_addrss":  signer.CosethAddress().String(),
	})

	// 创建 IPC 服务器
	server, err := ipc.NewServer(socketPath, signer)
	if err != nil {
		logger.Fatal("Failed to create IPC server", map[string]any{"error": err.Error()})
	}
	defer server.Stop()

	// 启动服务器
	if err := server.Start(); err != nil {
		logger.Fatal("Failed to start IPC server", map[string]any{"error": err.Error()})
	}

	logger.Info("Signer service started successfully", map[string]any{"socket": socketPath})

	// 等待中断信号
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	logger.Info("Shutting down signer service...")
}
