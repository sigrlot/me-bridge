package errors

import (
	"context"
	"fmt"
)

type ErrorHandler interface {
	HandleError(ctx context.Context, err error, metadata map[string]interface{}) error
}

var (
	ErrNotEnoughConfirmations = fmt.Errorf("not enough confirmations")       // 签名数量不足
	ErrNodeLagging            = fmt.Errorf("node is lagging behind cluster") // 节点块高落后

)
