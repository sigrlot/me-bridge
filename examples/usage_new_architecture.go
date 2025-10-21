package examples

import (
	"context"
	"math/big"

	bscchain "github.com/st-chain/me-bridge/chain/bsc"
	tronchain "github.com/st-chain/me-bridge/chain/tron"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

// 这个文件展示如何使用新架构创建跨链桥

// CreateBSCToTronBridge 创建 BSC -> Tron 的跨链桥
func CreateBSCToTronBridge(
	bscClient *bscchain.Client,
	tronClient *tronchain.Client,
	bscContractAddr string,
	tronContractAddr string,
	bscSigner signer.ETHSigner,
	tronSigner signer.TronSigner,
	logger log.Logger,
) (*relay.Bridge, error) {
	// 1. 创建 BSC Listener (监听 BSC 上的跨链事件)
	bscListener := bscchain.NewEventListener(bscClient, bscContractAddr, logger)

	// 2. 创建 Tron Executor (在 Tron 上执行跨链交易)
	tronExecutor := tronchain.NewTransactionExecutor(tronClient, tronSigner, nil, logger)

	// 3. 创建 BSC -> Tron 的 Tunnel
	bscToTronTunnel := relay.NewTunnel(
		"bsc-to-tron",
		bscListener,
		tronExecutor,
		relay.NewFileStateManager("./state/bsc_to_tron.json"),
	)

	// 4. 创建 Tron Listener (监听 Tron 上的跨链事件)
	tronListener := tronchain.NewEventListener(tronClient, tronContractAddr, logger)

	// 5. 创建 BSC Executor (在 BSC 上执行跨链交易)
	bscExecutor := bscchain.NewTransactionExecutor(bscClient, bscSigner, nil, logger)

	// 6. 创建 Tron -> BSC 的 Tunnel
	tronToBscTunnel := relay.NewTunnel(
		"tron-to-bsc",
		tronListener,
		bscExecutor,
		relay.NewFileStateManager("./state/tron_to_bsc.json"),
	)

	// 7. 创建 Bridge (组合两个 Tunnel)
	bridge := relay.NewBridge(
		"bsc-tron-bridge",
		bscToTronTunnel,
		tronToBscTunnel,
	)

	return bridge, nil
}

// RunBridge 运行跨链桥
func RunBridge(bridge *relay.Bridge) error {
	ctx := context.Background()

	// 启动桥 (nil 表示从保存的状态恢复)
	if err := bridge.Start(ctx, nil, nil); err != nil {
		return err
	}

	// 等待停止信号...
	// 实际应用中应该监听 os.Signal

	// 停止桥
	return bridge.Stop()
}

// Example_SingleTunnel 展示如何单独使用 Tunnel
func Example_SingleTunnel() error {
	// 假设已经创建好了 client, signer, logger
	var (
		bscClient       *bscchain.Client
		tronClient      *tronchain.Client
		bscContractAddr string
		tronSigner      signer.TronSigner
		logger          log.Logger
	)

	// 1. 创建 Listener
	listener := bscchain.NewEventListener(bscClient, bscContractAddr, logger)

	// 2. 创建 Executor
	executor := tronchain.NewTransactionExecutor(tronClient, tronSigner, nil, logger)

	// 3. 创建 StateManager
	stateManager := relay.NewFileStateManager("./state/my_tunnel.json")

	// 4. 创建 Tunnel
	tunnel := relay.NewTunnel(
		"my-tunnel",
		listener,
		executor,
		stateManager,
	)

	// 5. 启动 Tunnel (nil 表示从保存的状态恢复)
	ctx := context.Background()
	if err := tunnel.Start(ctx, nil); err != nil {
		return err
	}

	// 6. 检查健康状态
	health, err := tunnel.Health()
	if err != nil {
		return err
	}
	logger.Info("Tunnel health", map[string]any{
		"name":      health.Name,
		"isHealthy": health.IsHealthy,
		"height":    health.CurrentHeight.String(),
	})

	// 7. 停止 Tunnel
	return tunnel.Stop()
}

// Example_ManualMessageFlow 展示手动处理消息流（用于测试）
func Example_ManualMessageFlow() error {
	var (
		bscClient       *bscchain.Client
		tronClient      *tronchain.Client
		bscContractAddr string
		tronSigner      signer.TronSigner
		logger          log.Logger
	)

	ctx := context.Background()

	// 1. 创建 Listener
	listener := bscchain.NewEventListener(bscClient, bscContractAddr, logger)

	// 2. 创建消息通道
	msgChan := make(chan relay.Message, 100)

	// 3. 启动 Listener
	if err := listener.Start(ctx, big.NewInt(0), msgChan); err != nil {
		return err
	}
	defer listener.Stop()

	// 4. 创建 Executor
	executor := tronchain.NewTransactionExecutor(tronClient, tronSigner, nil, logger)

	// 5. 启动 Executor
	if err := executor.Start(ctx); err != nil {
		return err
	}
	defer executor.Stop()

	// 6. 手动处理消息
	for msg := range msgChan {
		logger.Info("Received message", map[string]any{
			"nonce": msg.GetNonce().String(),
		})

		// 执行消息
		if err := executor.Execute(ctx, msg); err != nil {
			logger.Error("Failed to execute message", map[string]any{
				"error": err,
			})
		}
	}

	return nil
}
