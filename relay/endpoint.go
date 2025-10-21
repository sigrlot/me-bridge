package relay

import (
	"math/big"

	"github.com/st-chain/me-bridge/signer"
)

type Endpoint interface {
	// GetInNonce 获取跨入状态信息
	GetInNonce() *big.Int
	// GetOutNonce 获取跨出状态信息
	GetOutNonce() *big.Int
	// close 关闭终端
	Close() error
}

// InEndpoint 代表跨链桥的跨入端
type InEndpoint interface {
	// SubscribeInMsgs 订阅跨入消息，消息通过通道发送
	SubscribeInMsgs(state *State, errs chan<- error) (queue *Queue, err error)
	// ProcessOutMsgs 处理批量跨出消息
	ProcessOutMsgs(msgs <-chan Message, feeCalculator FeeCalculator, signer signer.Signer, errs chan<- error) error

	// 组装Endpoint接口
	Endpoint
}

type OutEndpoint interface {
	// SubscribeOutMsgs 订阅批量跨出消息，返回消息通道
	SubscribeOutMsgs(state *State, errs chan<- error) (msgs *Queue, err error)
	// ProcessInMsgs 处理跨入消息
	ProcessInMsgs(msgs <-chan Message, feeCalculator FeeCalculator, signer signer.Signer, errs chan<- error) error

	// 组装Endpoint接口
	Endpoint
}
