package relay

import (
	"math/big"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay/store"
	"github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/types"
)

type State struct {
	Height     *big.Int
	EventNonce *big.Int
}

// InTunnel 处理跨入消息的通道
type InTunnel struct {
	path   string
	source InEndpoint
	target OutEndpoint

	// State      State
	StateStore store.StateStore
	// Queue      *Queue // 跨入消息队列（从源端订阅）

	signer        signer.Signer
	feeCalculator FeeCalculator

	errCh      chan error
	errHandler types.ErrorHandler // 错误处理器
	logger     log.Logger
}

func NewInTunnel(source InEndpoint, target OutEndpoint, key signer.Signer, feeCalculator FeeCalculator, errorHandler types.ErrorHandler) *InTunnel {
	return &InTunnel{
		path:          "InTunnel", // TODO: source.Name() + "->" + target.Name(),
		source:        source,
		target:        target,
		signer:        key,
		feeCalculator: feeCalculator,
		// Queue:         NewQueue(1024), // TODO: 缓冲大小配置化
		errHandler: errorHandler,
	}
}

// GetState 获取跨入状态信息
func (t *InTunnel) GetState() *State {
	return &State{}
}

// Start 启动 Tunnel
func (t *InTunnel) Start() error {
	state := t.GetState()

	// 订阅源端跨入消息
	queue, err := t.source.SubscribeInMsgs(state, t.errCh)
	if err != nil {
		// TODO: 退出订阅
		return t.HandleError(err, map[string]interface{}{
			"operation": "SubscribeToInMsgs",
		})
	}

	// 启动跨入消息处理协程
	if err := t.target.ProcessInMsgs(queue.OutChan(), t.feeCalculator, t.signer, t.errCh); err != nil {
		// 根据错误策略处理错误
		return t.HandleError(err, map[string]interface{}{
			"operation": "ProcessInMsgs",
		})
	}

	return nil
}

// HandleError 根据错误策略处理错误
func (t *InTunnel) HandleError(err error, metadata map[string]interface{}) error {
	t.logger.Error("handling error", metadata, map[string]any{
		"error": err,
	})

	// 调用错误处理器
	if t.errHandler != nil {
		t.errHandler.HandleError(nil, err, metadata)
	}

	// 重启 Tunnel
	t.Stop()
	return t.Start()
}

// Stop 停止 Tunnel
func (t *InTunnel) Stop() {
	t.source.Stop() // 停止源端订阅
	t.target.Stop() // 停止目标端处理
}

// OutTunnel 处理跨链出向消息的通道
type OutTunnel struct {
	Path   string
	source OutEndpoint
	target InEndpoint

	// PerOutState   MsgState
	// PerOutMsgs    chan PerOutMsg   // 跨出消息通道（从出端订阅）

	state      State
	stateStore store.StateStore
	queue      *Queue // 跨出批量消息通道（从出端订阅）

	signer        signer.Signer
	feeCalculator FeeCalculator

	errCh      chan error
	errHandler types.ErrorHandler // 错误处理器
	logger     log.Logger
}

func NewOutTunnel(source OutEndpoint, target InEndpoint, signer signer.Signer, feeCalculator FeeCalculator, errorHandler types.ErrorHandler) *OutTunnel {
	return &OutTunnel{
		Path:          "OutTunnel", // TODO: source.Name() + "->" + target.Name(),
		source:        source,
		target:        target,
		signer:        signer,
		feeCalculator: feeCalculator,
		// queue:         NewQueue(1024), // TODO: 缓冲大小配置化
		errHandler: errorHandler,
	}
}

// Init 同步确定性跨链信息
func (t *OutTunnel) GetState() *State {
	return &State{}
}

// Start 启动 Tunnel
func (t *OutTunnel) Start() error {
	state := t.GetState()

	queue, err := t.source.SubscribeOutMsgs(state, t.errCh)
	// 订阅源端批量跨出消息
	if err != nil {
		// TODO: 退出订阅
		return t.HandleError(err, map[string]interface{}{
			"operation": "SubscribeOutMsgs",
		})
	}

	// 启动批量跨出消息处理协程
	if err := t.target.ProcessOutMsgs(queue.OutChan(), t.feeCalculator, t.signer, t.errCh); err != nil {
		// 根据错误策略处理错误
		return t.HandleError(err, map[string]interface{}{
			"operation": "ProcessOutMsgs",
		})
	}

	return nil
}

// HandleError 根据错误策略处理错误
func (t *OutTunnel) HandleError(err error, metadata map[string]interface{}) error {
	t.logger.Error("handling error", metadata, map[string]any{
		"error": err,
	})

	// 调用错误处理器
	if t.errHandler != nil {
		t.errHandler.HandleError(nil, err, metadata)
	}

	// 重启 Tunnel
	t.Stop()
	return t.Start()
}

// Stop 停止 Tunnel
func (t *OutTunnel) Stop() {
	t.source.Stop() // 停止源端订阅和处理
	t.target.Stop() // 停止目标端处理
}
