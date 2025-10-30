package meta

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"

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

	relayCache RelayCache

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.RWMutex

	running bool
}

type RelayCache struct {
	Nonce  atomic.Uint64
	Quorum atomic.Pointer[big.Int]
	Powers sync.Map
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

	// 初始化 relay 缓存
	l.updateRelayerCache(l.ctx)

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
	l.ctx, l.cancel = context.WithCancel(ctx)

	// 先订阅实时事件（避免遗漏区块）
	if err := l.subscribeNewEvents(msgChan); err != nil {
		return fmt.Errorf("failed to subscribe to new events: %w", err)
	}

	// 获取历史事件
	curHeight, err := l.client.LatestHeight()
	if err != nil {
		return fmt.Errorf("failed to get latest height: %w", err)
	}

	if err := l.filterHistoricalEvents(fromHeight.Int64(), curHeight.Int64(), msgChan); err != nil {
		return fmt.Errorf("failed to filter historical events: %w", err)
	}

	l.logger.Info("BSC EventListener started", map[string]any{
		"fromHeight": fromHeight.String(),
		"curHeight":  curHeight.String(),
	})

	return nil
}

func (l *EventListener) subscribeNewEvents(msgChan chan<- relayer.Message) error {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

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

// filterHistoricalEvents 获取历史事件
func (l *EventListener) filterHistoricalEvents(fromHeight, toHeight int64, msgChan chan<- relayer.Message) error {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	for height := fromHeight; height <= toHeight; height++ {
		block, err := l.client.rpcClient.Block(ctx, &height)
		if err != nil {
			l.logger.Error("failed to fetch block", map[string]any{
				"height": height,
				"error":  err,
			})
			return err
		}

		for _, tx := range block.Block.Data.Txs {
			// 查询交易结果
			txResult, err := l.client.rpcClient.Tx(ctx, tx.Hash(), true)
			if err != nil {
				l.logger.Error("failed to fetch tx result", map[string]any{
					"height": height,
					"error":  err,
				})
				continue
			}

			// 构造 ResultEvent 结构，复用 parseEvents
			event := coretypes.ResultEvent{
				Data: &coretypes.ResultTx{
					TxResult: txResult.TxResult,
				},
			}
			if err := l.parseEvents(ctx, event, msgChan); err != nil {
				l.logger.Error("failed to parse events from history", map[string]any{
					"height": height,
					"error":  err,
				})
			}
		}
	}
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
		msg, err := l.parseEvent(ctx, data.Height, event)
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
func (l *EventListener) parseEvent(ctx context.Context, height int64, event abcitypes.Event) (msg relayer.Message, err error) {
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
		case sdk.AttributeKeyModule:
			msg.ChainName = attr.Value
		case gravitypes.AttributeKeyRelayerSetNonce:
			msg.RelayerNonce = utils.MustStringToUint64(attr.Value)
		case gravitypes.AttributeKeyRelayerSetLen:
			msg.Len = utils.MustStringToUint64(attr.Value)
		}
	}

	// 更新 relay 缓存
	if err := l.updateRelayerCache(ctx); err != nil {
		return msg, fmt.Errorf("failed to update relayer cache: %w", err)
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

	// 解析事件信息
	for _, attr := range event.Attributes {
		switch attr.Key {
		case sdk.AttributeKeyModule:
			rawEvent.ChainName = attr.Value
		case sdk.AttributeKeySender:
			rawEvent.Sender = attr.Value
		}
	}
	msg.RawData = rawEvent

	// 获取relay确认信息
	msg.NewRelayerNonce = l.relayCache.Nonce.Load()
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

	// 解析签名信息
	ConfirmPowerSum := big.NewInt(0)
	for _, confirm := range newResp.Confirms {
		// 确定验证人是否在当前验证人集合中
		powerAny, ok := l.relayCache.Powers.Load(confirm.ExternalAddress)
		if !ok {
			l.logger.Error("can not get relayer power in relayer set confirm", map[string]any{
				"chainName": msg.RawData.ChainName,
				"nonce":     msg.NewRelayerNonce,
				"relayer":   confirm.ExternalAddress,
			})

			// 注意: 验证人不在当前验证人集合中
			// 可能原因：
			// 1. 验证人集合被更新，可能是前一轮甚至前几轮的验证人
			// 2. 监听器未正确刷新验证人缓存
			// 3. 验证人的质押金额被扣至零（目前在链上禁用了处罚逻辑）
			continue
		}
		// 解析验证人
		power := powerAny.(uint64)
		ConfirmPowerSum.Add(ConfirmPowerSum, new(big.Int).SetUint64(power))
		msg.NewPowers = append(msg.NewPowers, power)
		msg.NewRelayers = append(msg.NewRelayers, confirm.ExternalAddress)

		// 解析签名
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

	// TODO: 需要中继器处理权重足够，但验证人数量不足的情况？（目前验证人不全的情况下，合约checkpoint逻辑过不了）

	// 判断确认权重阈值
	if ConfirmPowerSum.Cmp(l.relayCache.Quorum.Load()) < 0 {
		l.logger.Error("not enough power confirmations for relayer set update", map[string]any{
			"chainName":    msg.RawData.ChainName,
			"nonce":        msg.NewRelayerNonce,
			"confirmPower": ConfirmPowerSum.String(),
			"threshold":    l.relayCache.Quorum.Load().String(),
		})
		return nil, fmt.Errorf("%w: got %d, need %d", types.ErrNotEnoughConfirmations, ConfirmPowerSum.String(), l.relayCache.Quorum.Load().String())
	}

	// 获取当前relay集合信息
	msg.CurrentRelayerNonce = msg.NewRelayerNonce - 1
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

	// 获取batch交易信息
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

	// 设置batch交易信息
	msg.BatchTimeout = batchResp.Batch.BatchTimeout

	for _, tx := range batchResp.Batch.Transactions {
		msg.Receivers = append(msg.Receivers, tx.DestAddress)
		msg.Amounts = append(msg.Amounts, tx.Token.Amount.Uint64())
		msg.Fees = append(msg.Fees, tx.Fee.Amount.Uint64())
	}

	// 获取relay集合信息
	relaysResp, err := l.client.gravity.CurrentRelayerSet(ctx, &gravitypes.QueryCurrentRelayerSetRequest{
		ChainName: rawEvent.ChainName,
	})
	if err != nil {
		l.logger.Error("failed to get relayer set request", map[string]any{
			"chainName": rawEvent.ChainName,
			"nonce":     rawEvent.BatchNonce,
			"error":     err,
		})
		return nil, err
	}

	// 解析relay集合权重
	var relayPowers map[string]uint64
	for _, member := range relaysResp.RelayerSet.Members {
		relayPowers[member.ExternalAddress] = member.Power
	}

	// 获取batch确认信息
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
	if len(confirmResp.Confirms) < int(l.relayerQuorum.Load()) {
		l.logger.Error("not enough confirmations for outgoing batch", map[string]any{
			"chainName":     rawEvent.ChainName,
			"tokenContract": rawEvent.TokenContract,
			"batchNonce":    rawEvent.BatchNonce,
			"confirms":      len(confirmResp.Confirms),
			"threshold":     l.relayerQuorum.Load(),
		})
		return nil, fmt.Errorf("%w: got %d, need %d", types.ErrNotEnoughConfirmations, len(confirmResp.Confirms), l.relayerQuorum.Load())
	}

	for _, confirm := range confirmResp.Confirms {
		power := relayPowers[confirm.ExternalAddress]
		if power == 0 {
			l.logger.Error("can not get relayer power in batch confirm", map[string]any{
				"chainName":     rawEvent.ChainName,
				"tokenContract": rawEvent.TokenContract,
				"batchNonce":    rawEvent.BatchNonce,

				"relayNonce": rawEvent.BatchNonce,
				"relayer":    confirm.ExternalAddress,
			})
			continue
		}

		msg.Relayers = append(msg.Relayers, confirm.ExternalAddress)
		msg.Powers = append(msg.Powers, power)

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

func (l *EventListener) updateRelayerCache(ctx context.Context) error {
	chainName := l.client.Name()

	resp, err := l.client.gravity.CurrentRelayerSet(ctx, &gravitypes.QueryCurrentRelayerSetRequest{
		ChainName: chainName,
	})
	if err != nil {
		l.logger.Error("failed to get relayer set request", map[string]any{
			"chainName": chainName,
			"error":     err,
		})
		return err
	}

	var powerSum *big.Int
	for _, member := range resp.RelayerSet.Members {
		l.relayCache.Powers.Store(member.ExternalAddress, member.Power)
		powerSum.Add(powerSum, new(big.Int).SetUint64(member.Power))
	}

	quorum := utils.CalculateQuorum(powerSum)
	l.relayCache.Quorum.Store(quorum)
	l.relayCache.Nonce.Store(resp.RelayerSet.Nonce)

	l.logger.Info("cache relayer nonce and quorum", map[string]any{
		"chainName": chainName,
		"nonce":     resp.RelayerSet.Nonce,
		"quorum":    quorum,
	})

	return nil
}
