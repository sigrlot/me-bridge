package relay

import (
	"math/big"

	"github.com/st-chain/me-bridge/signer"
)

type Endpoint interface {
	// LatestHeight 获取最新高度
	LatestHeight() *big.Int
	// GetNonce 获取指定地址的 nonce
	GetNonce(address string) uint64
	// GetInState 获取跨入状态信息
	GetInState() (*big.Int, *big.Int) // 返回 (sequence, height)
	// GetPerOutState 获取预跨出状态信息
	GetPerOutState() (*big.Int, *big.Int) // 返回 (sequence, height)
	// GetBatchOutState 获取批量跨出状态信息
	GetBatchOutState() (*big.Int, *big.Int) // 返回 (sequence, height)
	// Start 启动终端
	Start() error
	// Stop 停止终端
	Stop() error
}

// InEndpoint 代表跨链桥的跨入端
type InEndpoint interface {
	// FilterInMsgs 获取历史跨入消息
	FilterInMsgs(fromHeight, toHeight *big.Int) ([]InMsg, error)
	// SubscribeToInMsgs 订阅跨入消息，消息通过通道发送
	SubscribeToInMsgs(msgs chan InMsg, errs chan error) error
	// ProcessBatchOutMsgs 处理批量跨出消息
	ProcessBatchOutMsgs(msgs <-chan BatchOutMsg, errs chan error, feeCalculator FeeCalculator, signer signer.Signer) error

	// 组装Endpoint接口
	Endpoint
}

type OutEndpoint interface {
	// ProcessInMsgs 处理跨入消息
	ProcessInMsgs(msgs <-chan InMsg, feeCalculator FeeCalculator, key signer.Signer) error
	// FilterPerOutMsgs 获取历史预跨出消息
	FilterPerOutMsgs(fromHeight, toHeight uint64) ([]PerOutMsg, error)
	// SubscribeToPerOutMsgs 订阅预跨出消息，消息通过通道发送
	SubscribeToPerOutMsgs(msgs chan PerOutMsg) error
	// ProcessPerOutMsgs 处理预跨出消息
	ProcessPerOutMsgs(msgs <-chan PerOutMsg, key signer.Signer) error
	// FilterBatchOutMsgs 获取历史批量跨出消息
	FilterBatchOutMsgs(fromHeight, toHeight uint64) ([]BatchOutMsg, error)
	// SubscribeToBatchOutMsgs 订阅批量跨出消息，返回消息通道
	SubscribeToBatchOutMsgs(msgs chan BatchOutMsg) error

	// 组装Endpoint接口
	Endpoint
}
