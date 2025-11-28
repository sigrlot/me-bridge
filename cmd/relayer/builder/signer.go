package builder

import (
	"fmt"
	"os"
	"strings"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/signer/grpc"
	"github.com/st-chain/me-bridge/signer/ipc"
	"github.com/st-chain/me-bridge/signer/key"
)

// SignerFactory 使用配置创建签名器
func SignerFactory(endpointType string, conf *config.SignerConfig) (signer.Signer, error) {
	switch conf.Type {
	case "grpc":
		return NewGRPCSignerFromConfig(endpointType, conf)
	case "local":
		return NewLocalSignerFromConfig(endpointType, conf)
	default:
		return nil, fmt.Errorf("unsupported signer type: %s", conf.Type)
	}
}

// NewGRPCSignerFromConfig 从配置创建 GRPC 签名器客户端
func NewGRPCSignerFromConfig(endpointType string, conf *config.SignerConfig) (signer.Signer, error) {
	envVarName := strings.ToUpper(endpointType) + "_VERIFY_KEY"
	verifyKey := os.Getenv(envVarName)
	if verifyKey == "" {
		return nil, fmt.Errorf("environment variable %s is not set", envVarName)
	}

	length := len(verifyKey)
	if length != 64 && length != 66 {
		return nil, fmt.Errorf("environment variable %s length is invalid: %d", envVarName, length)
	}

	msgSigner, err := key.NewECDSASigner(verifyKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create ECDSA signer from endpointType %s: %w", endpointType, err)
	}

	client, err := grpc.NewClient(conf.Path, msgSigner)
	if err != nil {
		return nil, fmt.Errorf("failed to create GRPC signer client: %w", err)
	}

	return client, nil
}

// NewIPCSignerFromConfig 从配置创建 IPC 签名器客户端
func NewIPCSignerFromConfig(endpointType string, conf *config.SignerConfig) (signer.Signer, error) {
	client, err := ipc.NewClient(conf.Path)
	if err != nil {
		return nil, fmt.Errorf("failed to create IPC signer client: %w", err)
	}

	return client, nil
}

// NewLocalSignerFromConfig 从环境变量中读取私钥并创建本地 ECDSA 签名器
// 环境变量命名规则：{ENDPOINTTYPE：SOURCE/TARGET}_PRIVATE_KEY
func NewLocalSignerFromConfig(endpointType string, conf *config.SignerConfig) (signer.Signer, error) {
	envVarName := strings.ToUpper(endpointType) + "_PRIVATE_KEY"
	privateKey := os.Getenv(envVarName)
	if privateKey == "" {
		return nil, fmt.Errorf("environment variable %s is not set", envVarName)
	}

	length := len(privateKey)
	if length != 64 && length != 66 {
		return nil, fmt.Errorf("environment variable %s length is invalid: %d", envVarName, length)
	}

	localSigner, err := key.NewECDSASigner(privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create ECDSA signer from endpointType %s: %w", endpointType, err)
	}

	return localSigner, nil
}
