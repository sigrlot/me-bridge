package relay

import (
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/types"
)

type MsgState struct {
	Height uint64
	ID     uint64
}

// InTunnel 处理跨入消息的通道
type InTunnel struct {
	Path   string
	Source InEndpoint
	Target OutEndpoint

	InState MsgState
	InMsgs  chan InMsg // 跨入消息通道（从源端订阅）

	Key           signer.Signer
	Nonce         uint64 // 当前使用的nonce
	TxRecorder    *TxRecorder
	FeeCalculator *FeeCalculator

	ErrorHandler types.ErrorHandler // 错误处理器
	logger       log.Logger
}

func NewInTunnel(source InEndpoint, target OutEndpoint, key signer.Signer, feeCalculator *FeeCalculator, errorHandler types.ErrorHandler) *InTunnel {
	return &InTunnel{
		Path:          "InTunnel", // TODO: source.Name() + "->" + target.Name(),
		Source:        source,
		Target:        target,
		Key:           key,
		TxRecorder:    NewTxRecorder(0),
		FeeCalculator: feeCalculator,
		InMsgs:        make(chan InMsg, 1024),
		ErrorHandler:  errorHandler,
	}
}

// SyncState 同步跨入状态信息
func (t *InTunnel) SyncState() {
	seq, height := t.Target.GetInState()
	t.InState.ID = seq
	t.InState.Height = height
	// t.Nonce = t.Target.GetNonce(t.Key.Address())
}

// GetHistoryInMsgs 获取历史链入消息
func (t *InTunnel) GetHistoryInMsgs() error {
	latestHeight := max(t.InState.Height, t.Source.LatestHeight())
	msgs, err := t.Source.FilterInMsgs(t.InState.Height, latestHeight)
	if err != nil {
		return err
	}
	for _, msg := range msgs {
		t.InMsgs <- msg
	}

	return nil
}

// Start 启动 Tunnel
func (t *InTunnel) Start() error {
	t.SyncState()

	// 同步源端历史跨入消息
	// TODO: 能否用订阅直接代替
	if err := t.GetHistoryInMsgs(); err != nil {
		return t.HandleError(err, map[string]interface{}{
			"operation": "GetHistoryInMsgs",
		})
	}

	// 订阅源端跨入消息
	if err := t.Source.SubscribeToInMsgs(t.InMsgs); err != nil {
		// TODO: 退出订阅
		return t.HandleError(err, map[string]interface{}{
			"operation": "SubscribeToInMsgs",
		})
	}

	// 启动跨入消息处理协程
	if err := t.Target.ProcessInMsgs(t.InMsgs); err != nil {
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
	if t.ErrorHandler != nil {
		t.ErrorHandler.HandleError(nil, err, metadata)
	}

	// 重启 Tunnel
	t.Stop()
	return t.Start()
}

// Stop 停止 Tunnel
func (t *InTunnel) Stop() {
	t.Source.Stop() // 停止源端订阅
	t.Target.Stop() // 停止目标端处理
}

// OutTunnel 处理跨链出向消息的通道
type OutTunnel struct {
	Path   string
	Source OutEndpoint
	Target InEndpoint

	PerOutState   MsgState
	BatchOutState MsgState
	PerOutMsgs    chan PerOutMsg   // 跨出消息通道（从出端订阅）
	BatchOutMsgs  chan BatchOutMsg // 跨出批量消息通道（从出端订阅）

	Key           signer.Signer
	Nonce         uint64 // 当前使用的nonce
	TxRecorder    *TxRecorder
	FeeCalculator *FeeCalculator

	ErrorHandler types.ErrorHandler // 错误处理器
	logger       log.Logger
}

func NewOutTunnel(source OutEndpoint, target InEndpoint, key signer.Signer, feeCalculator *FeeCalculator, errorHandler types.ErrorHandler) *OutTunnel {
	return &OutTunnel{
		Path:          "OutTunnel", // TODO: source.Name() + "->" + target.Name(),
		Source:        source,
		Target:        target,
		Key:           key,
		TxRecorder:    NewTxRecorder(0),
		FeeCalculator: feeCalculator,
		PerOutMsgs:    make(chan PerOutMsg, 1024),
		BatchOutMsgs:  make(chan BatchOutMsg, 1024),
		ErrorHandler:  errorHandler,
	}
}

// Init 同步确定性跨链信息
func (t *OutTunnel) Init() {
	// 获取预签名跨出状态
	seq, height := t.Target.GetPerOutState()
	t.PerOutState.ID = seq
	t.PerOutState.Height = height
	// 获取批量跨出状态
	seq, height = t.Target.GetBatchOutState()
	t.BatchOutState.ID = seq
	t.BatchOutState.Height = height
}

// GetHistoryPerOutMsgs 获取历史预签名跨出消息
func (t *OutTunnel) GetHistoryPerOutMsgs() error {
	latestHeight := max(t.PerOutState.Height, t.Source.LatestHeight())
	msgs, err := t.Source.FilterPerOutMsgs(t.PerOutState.Height, latestHeight)
	if err != nil {
		return err
	}
	for _, msg := range msgs {
		t.PerOutMsgs <- msg
	}

	return nil
}

// GetHistoryBatchOutMsgs 获取历史批量跨出消息
func (t *OutTunnel) GetHistoryBatchOutMsgs() error {
	latestHeight := max(t.BatchOutState.Height, t.Source.LatestHeight())
	msgs, err := t.Source.FilterBatchOutMsgs(t.BatchOutState.Height, latestHeight)
	if err != nil {
		return err
	}
	for _, msg := range msgs {
		t.BatchOutMsgs <- msg
	}

	return nil
}

// Start 启动 Tunnel
func (t *OutTunnel) Start() error {
	t.Init()

	// 同步源端历史预跨出消息
	// TODO: 能否用订阅直接代替
	if err := t.GetHistoryPerOutMsgs(); err != nil {
		return t.HandleError(err, map[string]interface{}{
			"operation": "GetHistoryPerOutMsgs",
		})
	}

	// 订阅源端预跨出消息
	if err := t.Source.SubscribeToPerOutMsgs(t.PerOutMsgs); err != nil {
		// TODO: 退出订阅
		return t.HandleError(err, map[string]interface{}{
			"operation": "SubscribeToPerOutMsgs",
		})
	}

	// 启动预跨出消息处理协程
	if err := t.Source.ProcessPerOutMsgs(t.PerOutMsgs); err != nil {
		// 根据错误策略处理错误
		return t.HandleError(err, map[string]interface{}{
			"operation": "ProcessPerOutMsgs",
		})
	}

	// 同步源端历史批量跨出消息
	// TODO: 能否用订阅直接代替
	if err := t.GetHistoryBatchOutMsgs(); err != nil {
		return t.HandleError(err, map[string]interface{}{
			"operation": "GetHistoryBatchOutMsgs",
		})
	}

	// 订阅源端批量跨出消息
	if err := t.Source.SubscribeToBatchOutMsgs(t.BatchOutMsgs); err != nil {
		// TODO: 退出订阅
		return t.HandleError(err, map[string]interface{}{
			"operation": "SubscribeToBatchOutMsgs",
		})
	}

	// 启动批量跨出消息处理协程
	if err := t.Target.ProcessBatchOutMsgs(t.BatchOutMsgs); err != nil {
		// 根据错误策略处理错误
		return t.HandleError(err, map[string]interface{}{
			"operation": "ProcessBatchOutMsgs",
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
	if t.ErrorHandler != nil {
		t.ErrorHandler.HandleError(nil, err, metadata)
	}

	// 重启 Tunnel
	t.Stop()
	return t.Start()
}

// Stop 停止 Tunnel
func (t *OutTunnel) Stop() {
	t.Source.Stop() // 停止源端订阅和处理
	t.Target.Stop() // 停止目标端处理
}
