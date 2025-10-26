package builder

import (
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/signer"
)

// SignerFactory 使用配置创建签名器
func SignerFactory(conf config.SignerConfig) (signer.Signer, error) {
	return nil, nil
}

// NewETHSignerWithConfig 使用配置创建以太坊签名器
func NewETHSignerWithConfig(conf config.SignerConfig) (signer.ETHSigner, error) {
	return nil, nil
}

// NewTronSignerWithConfig 使用配置创建波场签名器
func NewTronSignerWithConfig(conf config.SignerConfig) (signer.TronSigner, error) {
	return nil, nil
}
