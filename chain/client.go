package chain

import (
	"github.com/st-chain/me-bridge/infra"
)

type Client interface {
	TxHandler
	infra.Node
}
