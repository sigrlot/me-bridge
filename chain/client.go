package chain

import (
	"context"
	"math/big"
)

type Client interface {
	// String 返回客户端的描述性字符串
	String() string

	// LatestHeight 获取最新高度
	LatestHeight() (*big.Int, error)

	// CheckTransaction 检查交易状态
	CheckTransaction(ctx context.Context, trackedTx *TrackedTx) (err error)
}
