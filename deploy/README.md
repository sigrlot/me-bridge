# 部署说明

本项目支持通过 Docker Compose 快速部署 relayer 和 signer 服务。
注意：该部署模式非生产建议的部署模式，请充分考虑生产环境上的私钥安全性，建议采用 docker stack + docker secret 进行部署。

## 快速开始

1. 根据 `config/config.example.yaml` 配置 relayer 服务。
2. 根据 `deploy/compose/.env` 配置服务需要的环境变量（非安全操作：会在文件中暴露密码）。
3. 使用 `deploy/compose/docker-compose.yml` 启动单台 relayer 服务，其中包含该 relayer 专用的 GRPC 签名服务。
   ```shell
   cd deploy/compose
   docker-compose up -d
   ```

## 注意事项

1. relayer 服务支持本地模式、 GRPC 签名服务两种签名模式，请根据实际需求进行部署。
2. 生产环境上建议至少部署 4 台 relayer 服务实例，满足最小 BFT 容错要求。
