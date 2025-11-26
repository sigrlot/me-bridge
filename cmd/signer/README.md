# ECDSA Signer Service

独立的 ECDSA 签名服务，通过 gRPC 提供签名功能。

## 功能特性

- 独立进程运行，提高安全性
- 基于 gRPC 的接口
- 从环境变量读取私钥，避免命令行暴露
- 支持 BSC 签名
- 支持 Tron 签名
- 支持 Meta 签名

## 使用方法

1. 复制示例配置文件：

```bash
cp signer-config.example.yaml config.yaml
```

2. 编辑 `config.yaml` 配置网络、地址、验证公钥和日志设置。

3. 通过环境变量 `SIGNER_PRIVATE_KEY` 提供私钥：

```bash
# 设置环境变量后启动
export SIGNER_PRIVATE_KEY="dbcbc6b4ebfe5c6020628b4bc8f166fb5bd010e9b9998522216e27c4d42a52f8"
./signer --config config.yaml
```
