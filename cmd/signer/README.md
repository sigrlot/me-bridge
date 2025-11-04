# ECDSA Signer Service

独立的 ECDSA 签名服务，通过 Unix Socket IPC 提供签名功能。

## 功能特性

- 独立进程运行，提高安全性
- 基于 Unix Socket 的 IPC 接口
- 从环境变量读取私钥，避免命令行暴露
- 支持 Ethereum 签名
- 支持 Tron 签名
- 支持 Cosmos 签名

## 使用方法

通过环境变量 `SIGNER_PRIVATE_KEY` 提供私钥：

```bash
# 设置环境变量后启动
export SIGNER_PRIVATE_KEY="1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"
./signer --socket-path /tmp/signer.sock --log-level info

```
