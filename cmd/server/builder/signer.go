package builder

import (
	"fmt"
	"os"
	"strings"

	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/signer/ipc"
	"github.com/st-chain/me-bridge/signer/key"
)

// SignerFactory 使用配置创建签名器
func SignerFactory(network string, conf config.SignerConfig) (signer.Signer, error) {
	switch conf.Type {
	case "ipc":
		return NewIPCSignerFromConfig(network, conf)
	case "local":
		return NewLocalSignerFromConfig(network, conf)
	default:
		return nil, fmt.Errorf("unsupported signer type: %s", conf.Type)
	}
}

// NewIPCSignerFromConfig 从配置创建 IPC 签名器客户端
func NewIPCSignerFromConfig(network string, conf config.SignerConfig) (signer.Signer, error) {
	client, err := ipc.NewClient(conf.SocketPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create IPC signer client: %w", err)
	}

	return client, nil
}

// NewLocalSignerFromConfig 从环境变量中读取私钥并创建本地 ECDSA 签名器
// 环境变量命名规则：{NETWORK}_PRIVATE_KEY
func NewLocalSignerFromConfig(network string, conf config.SignerConfig) (signer.Signer, error) {
	envVarName := strings.ToUpper(network) + "_PRIVATE_KEY"
	privateKey := os.Getenv(envVarName)

	s, err := key.NewECDSASigner(privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create ECDSA signer: %w", err)
	}

	return s, nil
}
