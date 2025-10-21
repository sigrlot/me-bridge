# ME-Bridge 新架构使用指南

## 概述

新架构采用清晰的职责分离模式：

- **Client**: 纯粹的链 RPC 客户端
- **Listener**: 监听链上事件
- **Executor**: 执行跨链交易
- **Tunnel**: 单向通道（Listener + Executor + Queue）
- **Bridge**: 双向桥（两个 Tunnel）

## 快速开始

### 1. 创建 BSC 到 Tron 的桥

```go
package main

import (
    "context"
    "math/big"
    "os"
    "os/signal"
    "syscall"

    "github.com/st-chain/me-bridge/chain/bsc"
    "github.com/st-chain/me-bridge/chain/tron"
    "github.com/st-chain/me-bridge/relay"
    "github.com/st-chain/me-bridge/signer"
)

func main() {
    ctx := context.Background()

    // 1. 创建客户端
    bscClient := bsc.NewClient(big.NewInt(56), "https://bsc-rpc.com", "wss://bsc-ws.com", ...)
    bscClient.Connect()
    defer bscClient.Close()

    tronClient := tron.NewClient(big.NewInt(728126428), "https://api.trongrid.io", ...)
    tronClient.Connect()
    defer tronClient.Close()

    // 2. 创建 Listener（监听源链事件）
    bscListener := bsc.NewEventListener(bscClient, bscContractAddr, bscABI)
    tronListener := tron.NewEventListener(tronClient, tronContractAddr, tronABI)

    // 3. 创建 Executor（在目标链执行）
    tronExecutor := tron.NewTransactionExecutor(tronClient, tronABI, tronSigner, feeCalc)
    bscExecutor := bsc.NewTransactionExecutor(bscClient, bscABI, bscSigner, feeCalc)

    // 4. 创建状态管理器
    stateAB := relay.NewFileStateManager("state-bsc-to-tron.json")
    stateBA := relay.NewFileStateManager("state-tron-to-bsc.json")

    // 5. 创建 Tunnel（单向通道）
    tunnelBSCToTron := relay.NewTunnelV2(
        "BSC→Tron",
        bscListener,
        tronExecutor,
        stateAB,
    )

    tunnelTronToBSC := relay.NewTunnelV2(
        "Tron→BSC",
        tronListener,
        bscExecutor,
        stateBA,
    )

    // 6. 创建 Bridge（双向桥）
    bridge := relay.NewBridge(
        "BSC-Tron-Bridge",
        tunnelBSCToTron,
        tunnelTronToBSC,
    )

    // 7. 启动桥
    if err := bridge.Start(ctx, big.NewInt(1000), big.NewInt(2000)); err != nil {
        panic(err)
    }

    // 8. 等待退出信号
    sigChan := make(chan os.Signal, 1)
    signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
    <-sigChan

    // 9. 优雅关闭
    bridge.Stop()
}
```

## 组件详解

### Client（RPC 客户端）

```go
// BSC Client 示例
client := bsc.NewClient(
    chainID,
    rpcURI,
    wsURI,
    timeout,
)

// 连接
client.Connect()

// 基础查询
height, _ := client.GetLatestHeight()
balance, _ := client.GetBalance(addr)
nonce, _ := client.GetNonce(addr)

// 关闭
client.Close()
```

### Listener（事件监听器）

```go
// 创建监听器
listener := bsc.NewEventListener(client, contractAddr, abi)

// 启动监听（从特定高度开始）
msgChan := make(chan relay.Message, 100)
listener.Start(ctx, big.NewInt(1000), msgChan)

// 接收消息
for msg := range msgChan {
    fmt.Printf("Received message: %v\n", msg)
}

// 停止监听
listener.Stop()
```

### Executor（交易执行器）

```go
// 创建执行器
executor := tron.NewTransactionExecutor(
    client,
    abi,
    signer,
    feeCalculator,
)

// 启动执行器（初始化 nonce 等）
executor.Start(ctx)

// 执行消息
msg := relay.BatchOutMsg{...}
executor.Execute(ctx, msg)

// 停止执行器
executor.Stop()
```

### Tunnel（单向通道）

```go
// 创建通道
tunnel := relay.NewTunnelV2(
    "BSC→Tron",
    listener,
    executor,
    stateManager,
)

// 启动通道
tunnel.Start(ctx, big.NewInt(1000))

// 检查健康状态
health, _ := tunnel.Health()
fmt.Printf("Tunnel healthy: %v\n", health.IsHealthy)

// 停止通道
tunnel.Stop()
```

### Bridge（双向桥）

```go
// 创建桥
bridge := relay.NewBridge(name, tunnelAB, tunnelBA)

// 启动桥
bridge.Start(ctx, heightAB, heightBA)

// 检查健康状态
health, _ := bridge.Health()
fmt.Printf("Bridge healthy: %v\n", health.IsHealthy)

// 停止桥
bridge.Stop()
```

## 状态管理

### 文件状态管理器

```go
// 创建状态管理器
stateMgr := relay.NewFileStateManager("state.json")

// 加载状态
state, err := stateMgr.Load()

// 保存状态
state.Height = big.NewInt(2000)
state.EventNonce = big.NewInt(100)
stateMgr.Save(state)
```

### 状态文件格式

```json
{
  "Height": "2000",
  "EventNonce": "100"
}
```

## 监控和健康检查

### Tunnel 健康检查

```go
health, _ := tunnel.Health()

fmt.Printf("Source Chain: %s\n", health.SourceChainID)
fmt.Printf("Target Chain: %s\n", health.TargetChainID)
fmt.Printf("Current Height: %s\n", health.CurrentHeight)
fmt.Printf("Processed Nonce: %s\n", health.ProcessedNonce)
fmt.Printf("Pending Messages: %d\n", health.PendingMessages)
fmt.Printf("Is Healthy: %v\n", health.IsHealthy)
```

### Bridge 健康检查

```go
health, _ := bridge.Health()

fmt.Printf("Bridge: %s\n", health.Name)
fmt.Printf("Tunnel A→B: %v\n", health.TunnelAB.IsHealthy)
fmt.Printf("Tunnel B→A: %v\n", health.TunnelBA.IsHealthy)
fmt.Printf("Overall: %v\n", health.IsHealthy)
```

## 错误处理

### Listener 错误

```go
listenerHealth, _ := listener.Health()
if !listenerHealth.IsHealthy {
    fmt.Printf("Listener error: %v\n", listenerHealth.Error)
}
```

### Executor 错误

```go
executorHealth, _ := executor.Health()
if !executorHealth.IsHealthy {
    fmt.Printf("Executor error: %v\n", executorHealth.Error)
    fmt.Printf("Current nonce: %d\n", executorHealth.CurrentNonce)
    fmt.Printf("Balance: %s\n", executorHealth.Balance)
}
```

## 最佳实践

### 1. 优雅关闭

```go
// 捕获退出信号
sigChan := make(chan os.Signal, 1)
signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

// 等待信号
<-sigChan

// 先停止桥，再关闭客户端
bridge.Stop()
bscClient.Close()
tronClient.Close()
```

### 2. 定期健康检查

```go
go func() {
    ticker := time.NewTicker(30 * time.Second)
    defer ticker.Stop()

    for range ticker.C {
        health, err := bridge.Health()
        if err != nil || !health.IsHealthy {
            log.Error("Bridge unhealthy", map[string]any{
                "error": err,
                "health": health,
            })
            // 发送告警
        }
    }
}()
```

### 3. 状态持久化

```go
// 定期保存状态
go func() {
    ticker := time.NewTicker(5 * time.Second)
    defer ticker.Stop()

    for range ticker.C {
        stateMgr.Save(currentState)
    }
}()
```

## 迁移指南

### 从旧架构迁移

1. **替换 InEndpoint/OutEndpoint**

   ```go
   // 旧代码
   inEndpoint := chain.NewInCluster(...)
   outEndpoint := chain.NewOutCluster(...)

   // 新代码
   listener := bsc.NewEventListener(...)
   executor := tron.NewTransactionExecutor(...)
   ```

2. **替换 InTunnel/OutTunnel**

   ```go
   // 旧代码
   inTunnel := relay.NewInTunnel(source, target, signer, feeCalc, errHandler)
   outTunnel := relay.NewOutTunnel(source, target, signer, feeCalc, errHandler)

   // 新代码
   tunnel := relay.NewTunnelV2(name, listener, executor, stateMgr)
   ```

3. **替换 Relay**

   ```go
   // 旧代码
   relay := relay.NewRelay(source, target, ...)

   // 新代码
   bridge := relay.NewBridge(name, tunnelAB, tunnelBA)
   ```

## 下一步

1. 查看 `REFACTOR_PLAN.md` 了解重构进度
2. 查看 `examples/` 目录获取更多示例
3. 阅读各组件的接口文档
