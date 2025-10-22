package chain

import (
	"context"
	"math/big"
)

type Client interface {
	// LatestHeight 获取最新高度
	LatestHeight() (*big.Int, error)

	// GetPendingNonce 获取地址的待处理交易序号
	// GetMinPendingNonce(address string) (uint64, error)

	// CheckTransaction 检查交易状态
	CheckTransaction(ctx context.Context, trackedTx *TrackedTx) (err error)
}
