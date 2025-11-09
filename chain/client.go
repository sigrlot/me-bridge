package chain

import (
	"time"

	"github.com/st-chain/me-bridge/infra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

type Client interface {
	TxChecker
	infra.Node
}
