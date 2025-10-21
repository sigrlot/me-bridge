package chain

import "math/big"

type Client interface {
	// LatestHeight 获取最新高度
	LatestHeight() *big.Int

	// GetNonce 获取地址的最新交易序号
	GetNonce(address string) (uint64, error)

	// GetPendingNonce 获取地址的待处理交易序号
	GetMinPendingNonce(address string) (uint64, error)

	// WaitTransactionReceipt 等待交易回执
	WaitTransactionReceipt(txHash string) (any, error)
}
