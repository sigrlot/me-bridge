# ME Bridge

ME Bridge(Relayer) 是 MetaEarth 区块链的跨链中继服务，支持将 Ethereum、Tron 区块链的资产跨链到 MetaEarth 区块链进行交易。

## 快速开始

该部分为本地运行方式，如需使用 docker 部署，请参考 [deploy/README.md](deploy/README.md)。

### 构建项目

```bash
# 编译二进制文件
make build-relayer
```

### 配置服务

1. 复制配置文件示例：

```bash
# 复制配置文件
cp config/config.example.yaml config/config.yaml
```

2. 修改 `config/config.yaml` 配置文件，包括：区块链网络、合约地址、签名密钥、数据库连接等。

### 运行服务

```bash
# 运行本地服务
make run-relayer
```

## GRPC 签名服务

ME Bridge(Relayer) 支持独立的 GRPC 签名服务，通过 Unix Socket 与 Relayer 进行交互，提供更高的资产隔离安全性保证，建议生产环境使用。

### 构建项目

```bash
# 编译二进制文件
make build-relayer
```

### 运行服务

```bash
# 运行本地服务
make run-signer
```

### 使用服务

修改 `config/config.yaml` 配置文件，将签名模式修改为 `grpc`，以使用 GRPC 签名服务。

```yaml
# 配置示例
signer:
  type: "grpc"
  socket_path: "/var/run/signer/signer.sock"
```
