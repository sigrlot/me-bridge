.PHONY: help build build-relayer build-signer test clean docker-build docker-build-relayer docker-build-signer docker-push install run-relayer run-signer lint fmt deps

# 项目配置
PROJECT_NAME := me-bridge
DOCKER_REGISTRY ?= 192.168.0.79/me/bridge/
IMAGE_TAG ?= latest
GO_VERSION := 1.24.1

# 二进制文件路径
BIN_DIR := bin
RELAYER_BIN := $(BIN_DIR)/relayer
SIGNER_BIN := $(BIN_DIR)/signer

# Docker 镜像名称
RELAYER_IMAGE := $(DOCKER_REGISTRY)$(PROJECT_NAME)-relayer:$(IMAGE_TAG)
SIGNER_IMAGE := $(DOCKER_REGISTRY)$(PROJECT_NAME)-signer:$(IMAGE_TAG)

# Go 编译标志
LDFLAGS := -w -s
BUILD_FLAGS := -trimpath -ldflags="$(LDFLAGS)"

help: ## 显示帮助信息
	@echo "\n可用命令:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}"

deps: ## 下载依赖
	@echo "\n下载 Go 依赖..."
	go mod download
	go mod tidy

deps-vendor: ## 
	@echo "\n下载 Go 依赖..."
	go mod download
	go mod tidy
	go mod vendor

build: build-relayer build-signer ## 构建所有二进制文件

build-relayer: ## 构建 relayer 二进制文件
	@echo "\n构建 relayer..."
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build $(BUILD_FLAGS) -o $(RELAYER_BIN) ./cmd/relayer

build-signer: ## 构建 signer 二进制文件
	@echo "\n构建 signer..."
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build $(BUILD_FLAGS) -o $(SIGNER_BIN) ./cmd/signer

install: ## 安装二进制文件到 $GOPATH/bin
	@echo "\n安装二进制文件..."
	go install ./cmd/relayer
	go install ./cmd/signer

test: ## 运行测试
	@echo "\n运行测试..."
	go test -v -race -coverprofile=coverage.out ./...

test-coverage: test ## 运行测试并生成覆盖率报告
	@echo "\n生成覆盖率报告..."
	go tool cover -html=coverage.out -o coverage.html
	@echo "\n覆盖率报告已生成: coverage.html"

lint: ## 运行代码检查
	@echo "\n运行 golangci-lint..."
	@which golangci-lint > /dev/null || (echo "请先安装 golangci-lint: https://golangci-lint.run/usage/install/" && exit 1)
	golangci-lint run ./...

fmt: ## 格式化代码
	@echo "\n格式化代码..."
	go fmt ./...
	gofmt -s -w .

clean: ## 清理构建文件
	@echo "\n清理构建文件..."
	rm -rf $(BIN_DIR)
	rm -rf vendor
	rm -f coverage.out coverage.html

docker-build: docker-build-relayer docker-build-signer ## 构建所有 Docker 镜像

docker-build-relayer: deps-vendor ## 构建 relayer Docker 镜像
	@echo "\n构建 relayer Docker 镜像: $(RELAYER_IMAGE)"
	docker build -f deploy/Dockerfile-relayer -t $(RELAYER_IMAGE) .

docker-build-signer: ## 构建 signer Docker 镜像
	@echo "\n构建 signer Docker 镜像: $(SIGNER_IMAGE)"
	docker build -f deploy/Dockerfile-signer -t $(SIGNER_IMAGE) .

docker-push: docker-push-relayer docker-push-signer ## 推送所有 Docker 镜像到仓库

docker-push-relayer: ## 推送 relayer Docker 镜像
	@echo "\n推送 relayer Docker 镜像: $(RELAYER_IMAGE)"
	docker push $(RELAYER_IMAGE)

docker-push-signer: ## 推送 signer Docker 镜像
	@echo "\n推送 signer Docker 镜像: $(SIGNER_IMAGE)"
	docker push $(SIGNER_IMAGE)

run-relayer: build-relayer ## 运行 relayer（需要配置文件）
	@echo "\n运行 relayer..."
	$(RELAYER_BIN) start --config config/config.yaml

run-signer: build-signer ## 运行 signer（IPC 模式）
	@echo "\n运行 signer..."
	$(SIGNER_BIN) --socket-path /tmp/signer.sock --log-level info

migration: ## 运行数据库迁移
	@echo "\n运行数据库迁移..."
	go run ./db/migrate/migrate.go

.DEFAULT_GOAL := help
