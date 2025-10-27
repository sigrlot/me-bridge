package meta

import (
	"context"
	"fmt"
	"math/big"
	"sync"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"

	abcitypes "github.com/cometbft/cometbft/abci/types"
	coretypes "github.com/cometbft/cometbft/rpc/core/types"
	"github.com/st-chain/me-hub/x/gravity/types"
)

// var EventQuery = "message.action='/metaearth.gravity.MsgSendToExternal' or message.action='/metaearth.gravity.MsgRequestBatch'"
var EventQuery = "bonded_relayer or relayer_set_update" + " or " + "outgoing_batch"

// EventListener 实现 relay.Listener 接口，监听 Meta 链上的跨链事件
type EventListener struct {
	client *Client
	errCh  chan error
	logger *log.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.RWMutex

	running bool
}

// NewEventListener 创建新的 Meta 事件监听器，支持多个事件类型
func NewEventListener(client *Client, contractAddress string, eventTypes []string) *EventListener {
	return &EventListener{
		client: client,
		logger: log.WithComponent("meta-listener"),
	}
}

// Init 初始化监听器
func (l *EventListener) Init(errCh chan error) error {
	l.errCh = errCh
	l.ctx, l.cancel = context.WithCancel(context.Background())
	l.running = true

	return nil
}

// Status 返回监听器状态
func (l *EventListener) Status() (*relay.ListenerStatus, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return &relay.ListenerStatus{
		Name:       "meta-listener",
		EventNonce: big.NewInt(0), // 可根据实际事件更新
		IsRunning:  l.running,
	}, nil
}

// Subscribe 使用 Cosmos gRPC 订阅多个事件
func (l *EventListener) Subscribe(ctx context.Context, fromHeight *big.Int, msgChan chan<- relay.Message) error {
	outChan, err := l.client.rpcClient.Subscribe(ctx, "gravity_txs", EventQuery, 1024)
	if err != nil {
		return err
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-outChan:
				msg, err := l.parseEvent(event)
				if err != nil {
					err = fmt.Errorf("failed to parse event: %w", err)

					l.logger.Error(err.Error())
					l.errCh <- err
				}
				msgChan <- msg
			}
		}
	}()

	return nil
}

// parseEvent 解析事件并返回 relay.Message
func (l *EventListener) parseEvent(event coretypes.ResultEvent) (relay.Message, error) {
	// 根据事件类型处理
	data, ok := event.Data.(*coretypes.ResultTx)
	if !ok {
		return nil, fmt.Errorf("invalid event data type")
	}

	// 解析交易中的消息
	var msg relay.Message
	for _, event := range data.TxResult.Events {
		switch event.Type {
		case types.EventTypeOutgoingBatch:
			msg = l.parseOutgoingBatch(event)
		case types.EventTypeRelayerSetUpdate:
			msg = l.parseRelayerSetUpdate(data)
		}
	}

	return msg, nil
}

func (l *EventListener) parseOutgoingBatch(data abcitypes.Event) relay.CreateBatchMsg {
	return relay.CreateBatchMsg{
		BatchNonce: big.NewInt(0),
		TxHash:     "",
		TxIds:      "",
		Amount:     "",
		Timeout:    0,
	}
}

func (l *EventListener) parseRelayerSetUpdate(data *coretypes.ResultTx) relay.UpdateRelaySetMsg {
	return relay.UpdateRelaySetMsg{
		RelayNonce: 0,
		Len:        0,
	}
}
