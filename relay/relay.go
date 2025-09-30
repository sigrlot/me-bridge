package relay

import (
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/types"
)

// Relay 代表一个跨链桥，它包含源终端、目标终端和消息隧道
type Relay struct {
	Source    InEndpoint
	Target    OutEndpoint
	InTunnel  *InTunnel  // 跨入消息隧道
	OutTunnel *OutTunnel // 跨出消息隧道

	ErrorHandler types.ErrorHandler
	logger       *log.Logger
}

func NewRelay(source InEndpoint, target OutEndpoint, inTunnel *InTunnel, outTunnel *OutTunnel) *Relay {
	return &Relay{
		Source:    source,
		Target:    target,
		InTunnel:  inTunnel,
		OutTunnel: outTunnel,
	}
}

// GetStatus 返回中继器的当前状态
func (r *Relay) GetStatus() map[string]interface{} {
	// TODO: 返回状态信息
	return nil
}

func (r *Relay) Start() error {
	if err := r.InTunnel.Start(); err != nil {
		return r.HandleError(err, map[string]interface{}{
			"action": "start_in_tunnel",
		})
	}

	if err := r.OutTunnel.Start(); err != nil {
		return r.HandleError(err, map[string]interface{}{
			"action": "start_out_tunnel",
		})
	}

	return nil
}

func (r *Relay) HandleError(err error, metadata map[string]interface{}) error {
	r.logger.Error("handling error", metadata, map[string]any{
		"error": err,
	})

	// 调用错误处理器
	if r.ErrorHandler != nil {
		r.ErrorHandler.HandleError(nil, err, metadata)
	}

	return err
}

func (r *Relay) Stop() {
	r.InTunnel.Stop()
	r.OutTunnel.Stop()
}
