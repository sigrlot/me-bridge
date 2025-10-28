package meta

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sync"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	"github.com/st-chain/me-bridge/types"
	"github.com/st-chain/me-bridge/utils"

	abcitypes "github.com/cometbft/cometbft/abci/types"
	coretypes "github.com/cometbft/cometbft/rpc/core/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// var EventQuery = "message.action='/metaearth.gravity.MsgSendToExternal' or message.action='/metaearth.gravity.MsgRequestBatch'"
var EventQuery = "bonded_relayer or relayer_set_update" + " or " + "outgoing_batch"

// EventListener 实现 relayer.Listener 接口，监听 Meta 链上的跨链事件
type EventListener struct {
	client *Client
	errCh  chan error
	logger *log.Logger

	confirmationThreshold int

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
func (l *EventListener) Status() (*relayer.ListenerStatus, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return &relayer.ListenerStatus{
		Name:       "meta-listener",
		EventNonce: 0,
		IsRunning:  l.running,
	}, nil
}

// Subscribe 使用 Cosmos gRPC 订阅多个事件
func (l *EventListener) Subscribe(ctx context.Context, fromHeight *big.Int, msgChan chan<- relayer.Message) error {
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
				err := l.parseEvents(ctx, event, msgChan)
				if err != nil {
					err = fmt.Errorf("failed to parse event: %w", err)
					l.logger.Error(err.Error())
					l.errCh <- err
				}
			}
		}
	}()

	return nil
}

// parseEvents 解析事件列表
func (l *EventListener) parseEvents(ctx context.Context, event coretypes.ResultEvent, msgChan chan<- relayer.Message) error {
	data, ok := event.Data.(*coretypes.ResultTx)
	if !ok {
		return fmt.Errorf("invalid event data type")
	}

	// 解析交易中的事件列表
	for _, event := range data.TxResult.Events {
		msg, err := l.parseEvent(ctx, event)
		if err != nil {
			if errors.Is(err, types.ErrNotEnoughConfirmations) {
				l.logger.Warn("message need not to parse because insufficient confirmations", map[string]any{
					"event": event.Type,
				})
				continue
			}

			return fmt.Errorf("failed to parse event: %w", err)
		}
		msgChan <- msg
	}

	return nil
}

// parseEvent 解析事件并返回 relayer.Message
func (l *EventListener) parseEvent(ctx context.Context, event abcitypes.Event) (msg relayer.Message, err error) {
	switch event.Type {
	case gravitypes.EventTypeRelayerSetUpdate:
		// relay更新事件
		return l.parseRelayerSetUpdateEvent(ctx, event)
	case gravitypes.EventTypeRelayerSetConfirm:
		// relay更新确认事件
		return l.parseRelayerSetConfirmEvent(ctx, event)
	case gravitypes.EventTypeOutgoingBatch:
		// 批量转账事件
		return l.parseOutgoingBatch(ctx, event)
	case gravitypes.EventTypeOutgoingBatchConfirm:
		// 批量转账确认事件
		return l.parseOutgoingBatchConfirmEvent(ctx, event)
	}

	return msg, nil
}

// parseRelayerSetUpdateEvent 解析relay集合更新事件
func (l *EventListener) parseRelayerSetUpdateEvent(ctx context.Context, event abcitypes.Event) (relayer.RelaySetConfirmMsg, error) {
	msg := relayer.RelaySetConfirmMsg{}
	for _, attr := range event.Attributes {
		switch attr.Key {
		case gravitypes.AttributeKeyRelayerSetNonce:
			msg.RelayerNonce = utils.MustStringToUint64(attr.Value)
		case gravitypes.AttributeKeyRelayerSetLen:
			msg.Len = utils.MustStringToUint64(attr.Value)
		}
	}

	return msg, nil
}

// parseRelayerSetConfirmEvent 解析relay集合确认事件
func (l *EventListener) parseRelayerSetConfirmEvent(ctx context.Context, event abcitypes.Event) (*relayer.RelaySetUpdateMsg, error) {
	ctx, cancel := context.WithTimeout(ctx, l.client.timeout)
	defer cancel()

	var (
		msg      *relayer.RelaySetUpdateMsg
		rawEvent *relayer.RelaySetConfirmEvent
	)

	for _, attr := range event.Attributes {
		switch attr.Key {
		case sdk.AttributeKeyModule:
			rawEvent.ChainName = attr.Value
		case sdk.AttributeKeySender:
			rawEvent.Sender = attr.Value
		}
	}
	msg.RawData = rawEvent

	// 获取最新relay集合信息
	msg.NewRelayerNonce = msg.RawData.RelayerNonce
	newResp, err := l.client.gravity.RelayerSetConfirmsByNonce(ctx, &gravitypes.QueryRelayerSetConfirmsByNonceRequest{
		ChainName: msg.RawData.ChainName,
		Nonce:     msg.NewRelayerNonce,
	})
	if err != nil {
		l.logger.Error("failed to get relayer set confirm by nonce", map[string]any{
			"chainName": msg.RawData.ChainName,
			"nonce":     msg.NewRelayerNonce,
			"error":     err,
		})
		return nil, err
	}
	if len(newResp.Confirms) < l.confirmationThreshold {
		l.logger.Error("not enough confirmations for relayer set update", map[string]any{
			"chainName": msg.RawData.ChainName,
			"nonce":     msg.NewRelayerNonce,
			"confirms":  len(newResp.Confirms),
			"threshold": l.confirmationThreshold,
		})
		return nil, fmt.Errorf("not enough confirmations: %d/%d", len(newResp.Confirms), l.confirmationThreshold)
	}

	for _, confirm := range newResp.Confirms {
		msg.NewRelayers = append(msg.NewRelayers, confirm.ExternalAddress)
		msg.NewPowers = append(msg.NewPowers, confirm.Power) // TODO: 查询结果中增加 powers

		v, r, s := utils.MustSignatureToVRS([]byte(confirm.Signature))
		if err != nil {
			l.logger.Error("failed to parse signature", map[string]any{
				"chainName": msg.RawData.ChainName,
				"nonce":     msg.NewRelayerNonce,
				"error":     err,
			})
			return nil, err
		}
		msg.Vs = append(msg.Vs, v)
		msg.Rs = append(msg.Rs, r)
		msg.Ss = append(msg.Ss, s)
	}

	// 获取当前relay集合信息
	msg.CurrentRelayerNonce = msg.RawData.RelayerNonce - 1
	currentResp, err := l.client.gravity.RelayerSetConfirmsByNonce(ctx, &gravitypes.QueryRelayerSetConfirmsByNonceRequest{
		ChainName: msg.RawData.ChainName,
		Nonce:     msg.CurrentRelayerNonce,
	})
	if err != nil {
		l.logger.Error("failed to get relayer set confirm by nonce", map[string]any{
			"chainName": msg.RawData.ChainName,
			"nonce":     msg.CurrentRelayerNonce,
			"error":     err,
		})
		return nil, err
	}
	for _, confirm := range currentResp.Confirms {
		msg.CurrentRelayers = append(msg.CurrentRelayers, confirm.ExternalAddress)
		msg.CurrentPowers = append(msg.CurrentPowers, confirm.Power) // TODO: 查询结果中增加 powers

	}

	return msg, nil
}

// parseRelayerSetConfirmEvent 解析批量转账事件
func (l *EventListener) parseOutgoingBatch(ctx context.Context, event abcitypes.Event) (relayer.OutgoingBatchConfirmMsg, error) {
	msg := relayer.OutgoingBatchConfirmMsg{}
	for _, attr := range event.Attributes {
		switch attr.Key {
		case gravitypes.AttributeKeyOutgoingBatchNonce:
			msg.BatchNonce = utils.MustStringToUint64(attr.Value)
		case gravitypes.AttributeKeyOutgoingTxIds:
			msg.TxIds = attr.Value
		case gravitypes.AttributeKeyOutgoingBatchTimeout:
			msg.BatchTimeout = utils.MustStringToUint64(attr.Value)
		}
	}

	return msg, nil
}

// parseOutgoingBatchConfirmEvent 解析批量转账确认事件
func (l *EventListener) parseOutgoingBatchConfirmEvent(ctx context.Context, event abcitypes.Event) (*relayer.OutgoingBatchMsg, error) {
	ctx, cancel := context.WithTimeout(ctx, l.client.timeout)
	defer cancel()

	var (
		msg      *relayer.OutgoingBatchMsg
		rawEvent *relayer.OutgoingBatchConfirmEvent
	)

	// 解析事件
	for _, attr := range event.Attributes {
		switch attr.Key {
		case sdk.AttributeKeyModule:
			rawEvent.ChainName = attr.Value
		case gravitypes.AttributeKeyTokenContract:
			rawEvent.TokenContract = attr.Value
		case gravitypes.AttributeKeyOutgoingBatchNonce:
			rawEvent.BatchNonce = utils.MustStringToUint64(attr.Value)
		case sdk.AttributeKeySender:
			rawEvent.Sender = attr.Value
		}
	}
	msg.RawData = rawEvent

	// 获取batch信息
	batchResp, err := l.client.gravity.BatchRequestByNonce(ctx, &gravitypes.QueryBatchRequestByNonceRequest{
		ChainName:     rawEvent.ChainName,
		TokenContract: rawEvent.TokenContract,
		Nonce:         rawEvent.BatchNonce,
	})
	if err != nil {
		l.logger.Error("failed to get batch info", map[string]any{
			"chainName":     rawEvent.ChainName,
			"tokenContract": rawEvent.TokenContract,
			"nonce":         rawEvent.BatchNonce,
			"error":         err,
		})
		return nil, err
	}
	msg.BatchTimeout = batchResp.Batch.BatchTimeout

	for _, tx := range batchResp.Batch.Transactions {
		// TODO: 是否支持多币种？创建batch的时候传入了tokenContract
		msg.Receivers = append(msg.Receivers, tx.DestAddress)
		msg.Amounts = append(msg.Amounts, tx.Token.Amount.Uint64())
		msg.Fees = append(msg.Fees, tx.Fee.Amount.Uint64())
	}

	// 获取relay确认信息
	confirmResp, err := l.client.gravity.BatchConfirms(ctx, &gravitypes.QueryBatchConfirmsRequest{
		ChainName:     rawEvent.ChainName,
		TokenContract: rawEvent.TokenContract,
		Nonce:         rawEvent.BatchNonce,
	})
	if err != nil {
		l.logger.Error("failed to get batch confirms", map[string]any{
			"chainName":     rawEvent.ChainName,
			"tokenContract": rawEvent.TokenContract,
			"nonce":         rawEvent.BatchNonce,
			"error":         err,
		})
		return nil, err
	}

	// 解析relay确认信息
	if len(confirmResp.Confirms) < l.confirmationThreshold {
		return nil, fmt.Errorf("%w: got %d, need %d", types.ErrNotEnoughConfirmations, len(confirmResp.Confirms), l.confirmationThreshold)
	}

	for _, confirm := range confirmResp.Confirms {
		msg.Relayers = append(msg.Relayers, confirm.ExternalAddress)
		msg.Powers = append(msg.Powers, confirm.Power) // TODO: 查询结果中增加 powers

		v, r, s := utils.MustSignatureToVRS([]byte(confirm.Signature))
		if err != nil {
			l.logger.Error("failed to parse signature", map[string]any{
				"chainName":     rawEvent.ChainName,
				"tokenContract": rawEvent.TokenContract,
				"nonce":         rawEvent.BatchNonce,
				"error":         err,
			})
			return nil, err
		}
		msg.Vs = append(msg.Vs, v)
		msg.Rs = append(msg.Rs, r)
		msg.Ss = append(msg.Ss, s)
	}

	msg.CompositeNonce = [2]uint64{0, rawEvent.BatchNonce} // TODO: 填充正确的 CompositeNonce[0]

	return msg, nil
}
