package builder

import (
	"github.com/st-chain/me-bridge/config"
	"github.com/st-chain/me-bridge/signer"
)

func SignerFactory(conf config.SignerConfig) (signer.Signer, error) {
	return nil, nil
}

func NewETHSignerWithConfig(conf config.SignerConfig) (signer.ETHSigner, error) {
	return nil, nil
}

func NewTronSignerWithConfig(conf config.SignerConfig) (signer.TronSigner, error) {
	return nil, nil
}
