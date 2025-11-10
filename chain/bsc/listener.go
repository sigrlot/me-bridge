package bsc

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
)

// BSC 事件签名
var (
	AddBridgeTokenSignature           = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
	SendToMeSignature                 = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,bytes32,bytes32,uint256,uint256)"))
	RelayerSetUpdatedSignature        = crypto.Keccak256Hash([]byte("RelayerSetUpdatedEvent(uint256,uint256,address[],uint256[])"))
	TransactionBatchExecutedSignature = crypto.Keccak256Hash([]byte("TransactionBatchExecutedEvent(uint256,address,uint256)"))
)

// BSC 事件订阅主题
var EventTopics = [][]common.Hash{
	{SendToMeSignature, AddBridgeTokenSignature, RelayerSetUpdatedSignature, TransactionBatchExecutedSignature},
}

// EventListener 实现 relayer.Listener 接口，监听 BSC 链上的跨链事件
type EventListener struct {
	client        *Client
	confirmBlocks uint64 // 确认区块数
	status        *relayer.ListenerStatus

	errCh  chan error
	logger *log.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewEventListener 创建新的 BSC 事件监听器
func NewEventListener(client *Client, confirmBlocks uint64) *EventListener {
	status := &relayer.ListenerStatus{
		Name: client.Name() + "-listener",
	}
	status.Height.Store(0)
	status.EventNonce.Store(0)
	status.IsRunning.Store(false)

	return &EventListener{
		client:        client,
		confirmBlocks: confirmBlocks,
		status:        status,
		logger:        log.WithComponent(client.Name() + "-listener"),
	}
}

// Init 初始化监听器
func (l *EventListener) Init(errCh chan error) error {
	l.ctx, l.cancel = context.WithCancel(context.Background())
	l.errCh = errCh

	return nil
}

// Close 关闭监听器
func (l *EventListener) Close() error {
	if l.cancel != nil {
		l.cancel()
	}
	l.wg.Wait()

	l.logger.Info("BSC EventListener closed")
	return nil
}

// Status 返回监听器状态
func (l *EventListener) Status() relayer.ListenerStatus {
	return *l.status
}

// Subscribe 开始监听事件
func (l *EventListener) Subscribe(fromHeight uint64, msgChan chan<- relayer.Message) error {
	// 更新状态
	l.status.Height.Store(fromHeight)
	l.status.IsRunning.Store(true)

	// 启动解析循环
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		defer l.status.IsRunning.Store(false)

		l.parseLoop(msgChan)
	}()

	l.logger.Info("BSC EventListener started", map[string]any{
		"fromHeight": fromHeight,
	})

	return nil
}

// parseLoop 解析区块并提取跨链事件
func (l *EventListener) parseLoop(msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(3 * time.Second) // BSC 出块时间约 3 秒
	defer ticker.Stop()

	for {
		select {
		case <-l.ctx.Done():
			l.logger.Info("parseLoop stopped", map[string]any{
				"reason": l.ctx.Err(),
				"height": l.status.Height.Load(),
			})
			return

		case <-ticker.C:
			latestHeight := l.client.LatestHeight()
			parseHeight := l.status.Height.Load()

			// 解析所有待处理区块
			for parseHeight <= latestHeight-l.confirmBlocks {
				// 避免循环阻塞
				select {
				case <-l.ctx.Done():
					return
				default:
				}

				// 解析单个区块
				msgs, err := l.parseBlock(parseHeight)
				if err != nil {
					l.logger.Error("Failed to parse block", map[string]any{
						"block": parseHeight,
						"error": err,
					})

					// 发送错误并退出
					select {
					case l.errCh <- err:
						l.logger.Info("Sent error to error channel", map[string]any{
							"block": parseHeight,
							"error": err,
						})
					default:
						l.logger.Info("Error channel full, error not sent", map[string]any{
							"block": parseHeight,
							"error": err,
						})
					}
					return
				}

				// 推送消息
				for _, msg := range msgs {
					select {
					case msgChan <- msg:
						nonceType, nonce := msg.GetNonce()
						l.logger.Debug("Message sent", map[string]any{
							"msgType":   fmt.Sprintf("%T", msg),
							"nonceType": nonceType,
							"nonce":     nonce,
							"height":    parseHeight,
						})
					case <-l.ctx.Done():
						return
					}
				}

				// 更新解析高度
				parseHeight++
				l.status.Height.Store(parseHeight)
			}
		}
	}
}

// parseBlock 解析单个区块
func (l *EventListener) parseBlock(height uint64) ([]relayer.Message, error) {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	msgs := []relayer.Message{}

	block := new(big.Int).SetUint64(height)
	query := ethereum.FilterQuery{
		FromBlock: block,
		ToBlock:   block,
		Addresses: []common.Address{common.HexToAddress(l.client.contract.Address)},
		Topics:    EventTopics,
	}

	rawLogs, err := l.client.client.FilterLogs(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("filter logs failed: %w", err)
	}

	if len(rawLogs) > 0 {
		l.logger.Info("Found events", map[string]any{
			"height": height,
			"count":  len(rawLogs),
		})
	}

	for _, rawLog := range rawLogs {
		msg, err := l.parseEvent(rawLog)
		if err != nil {
			l.logger.Error("Failed to parse event", map[string]any{
				"txHash": rawLog.TxHash.Hex(),
				"error":  err,
			})
			return nil, fmt.Errorf("parse event failed: %w", err)
		}
		msgs = append(msgs, msg)
	}

	return msgs, nil
}

// parseEvent 解析事件日志为消息
func (l *EventListener) parseEvent(rawLog types.Log) (relayer.Message, error) {
	// 校验事件签名
	switch rawLog.Topics[0] {
	case AddBridgeTokenSignature:
		return l.parseAddBridgeTokenEvent(rawLog)
	case SendToMeSignature:
		return l.parseSendToMeEvent(rawLog)
	case RelayerSetUpdatedSignature:
		return l.parseRelayerSetUpdatedEvent(rawLog)
	case TransactionBatchExecutedSignature:
		return l.parseTransactionBatchExecutedEvent(rawLog)
	default:
		l.logger.Error("Unexpected event topic", map[string]any{
			"address": rawLog.Address.Hex(),
			"block":   rawLog.BlockNumber,
			"txHash":  rawLog.TxHash.Hex(),
			"topic":   rawLog.Topics[0].Hex(),
		})
		return nil, fmt.Errorf("unexpected event topic %s", rawLog.Topics[0].Hex())
	}
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent
func (l *EventListener) parseAddBridgeTokenEvent(rawLog types.Log) (relayer.AddBridgeTokenMsg, error) {
	if rawLog.Topics[0] != AddBridgeTokenSignature {
		return relayer.AddBridgeTokenMsg{}, fmt.Errorf("unexpected event topic for AddBridgeTokenEvent")
	}

	if len(rawLog.Topics) < 2 {
		return relayer.AddBridgeTokenMsg{}, fmt.Errorf("invalid AddBridgeTokenEvent: not enough topics")
	}

	tokenContract := common.BytesToAddress(rawLog.Topics[1].Bytes()).Hex()
	event := l.client.contract.ABI.Events["AddBridgeTokenEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(rawLog.Data)
	if err != nil {
		return relayer.AddBridgeTokenMsg{}, fmt.Errorf("failed to unpack AddBridgeTokenEvent data: %w", err)
	}

	msg := relayer.AddBridgeTokenMsg{
		Network:       l.client.Name(),
		TokenContract: tokenContract,
		BlockHeight:   rawLog.BlockNumber,
		Name:          values[0].(string),
		Symbol:        values[1].(string),
		Decimals:      values[2].(uint64),
		EventNonce:    values[3].(uint64),
	}
	if !msg.Verify() {
		return relayer.AddBridgeTokenMsg{}, fmt.Errorf("invalid AddBridgeTokenMsg data")
	}

	l.logger.Info("Parsed AddBridgeTokenEvent", map[string]any{
		"token":    tokenContract,
		"name":     values[0].(string),
		"symbol":   values[1].(string),
		"decimals": values[2].(uint64),
		"nonce":    values[3].(*big.Int).String(),
	})

	return msg, nil
}

// parseSendToMeEvent 解析 SendToMeEvent
func (l *EventListener) parseSendToMeEvent(rawLog types.Log) (relayer.SendToMeMsg, error) {
	if rawLog.Topics[0] != SendToMeSignature {
		return relayer.SendToMeMsg{}, fmt.Errorf("unexpected event topic %s for SendToMeEvent", rawLog.Topics[0].Hex())
	}

	if len(rawLog.Topics) < 4 {
		return relayer.SendToMeMsg{}, fmt.Errorf("invalid SendToMeEvent: not enough topics")
	}

	event := l.client.contract.ABI.Events["SendToMeEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(rawLog.Data)
	if err != nil {
		return relayer.SendToMeMsg{}, fmt.Errorf("failed to unpack SendToMeEvent data: %w", err)
	}

	tokenContract := common.BytesToAddress(rawLog.Topics[1].Bytes()).Hex()
	sender := common.BytesToAddress(rawLog.Topics[2].Bytes()).Hex()
	receiver := common.BytesToAddress(rawLog.Topics[3].Bytes()).Hex()
	amount := values[0].(*big.Int)
	nonce := values[1].(uint64)

	msg := relayer.SendToMeMsg{
		Network:       l.client.Name(),
		TokenContract: tokenContract,
		BlockHeight:   rawLog.BlockNumber,
		Sender:        sender,
		Receiver:      receiver,
		Amount:        amount.String(),
		EventNonce:    nonce,
	}
	if !msg.Verify() {
		return relayer.SendToMeMsg{}, fmt.Errorf("invalid SendToMeMsg data")
	}

	l.logger.Info("Parsed SendToMeEvent", map[string]any{
		"token":    tokenContract,
		"sender":   sender,
		"receiver": receiver,
		"amount":   amount.String(),
		"nonce":    nonce,
	})

	return msg, nil
}

// parseRelayerSetUpdatedEvent 解析 RelayerSetUpdatedEvent
func (l *EventListener) parseRelayerSetUpdatedEvent(rawLog types.Log) (relayer.RelayerSetUpdateClaimMsg, error) {
	if rawLog.Topics[0] != RelayerSetUpdatedSignature {
		return relayer.RelayerSetUpdateClaimMsg{}, fmt.Errorf("unexpected event topic %s for RelayerSetUpdatedEvent", rawLog.Topics[0].Hex())
	}

	if len(rawLog.Topics) < 2 {
		return relayer.RelayerSetUpdateClaimMsg{}, fmt.Errorf("invalid RelayerSetUpdatedEvent: not enough topics")
	}

	// Topics[1] 是 indexed _newRelayerSetNonce
	relayerSetNonce := new(big.Int).SetBytes(rawLog.Topics[1].Bytes()).Uint64()

	// 解析非索引字段: _eventNonce, _relayers, _powers
	event := l.client.contract.ABI.Events["RelayerSetUpdatedEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(rawLog.Data)
	if err != nil {
		return relayer.RelayerSetUpdateClaimMsg{}, fmt.Errorf("failed to unpack RelayerSetUpdatedEvent data: %w", err)
	}

	eventNonce := values[0].(*big.Int).Uint64()
	relayersRaw := values[1].([]common.Address)
	powersRaw := values[2].([]*big.Int)

	// 转换地址数组
	members := make([]string, len(relayersRaw))
	for i, addr := range relayersRaw {
		members[i] = addr.Hex()
	}

	// 获取交易发送者作为 relayer_address
	tx, _, err := l.client.client.TransactionByHash(context.Background(), rawLog.TxHash)
	if err != nil {
		return relayer.RelayerSetUpdateClaimMsg{}, fmt.Errorf("failed to get transaction: %w", err)
	}

	msg, err := l.client.client.TransactionSender(context.Background(), tx, rawLog.BlockHash, rawLog.TxIndex)
	if err != nil {
		return relayer.RelayerSetUpdateClaimMsg{}, fmt.Errorf("failed to get transaction sender: %w", err)
	}

	claimMsg := relayer.RelayerSetUpdateClaimMsg{
		BaseMsg: relayer.BaseMessage{
			Network: l.client.Name(),
			Height:  rawLog.BlockNumber,
			TxHash:  rawLog.TxHash.Hex(),
		},
		ChainName:       l.client.Name(),
		EventNonce:      eventNonce,
		RelayerSetNonce: relayerSetNonce,
		Members:         members,
		RelayerAddress:  msg.Hex(),
	}

	if !claimMsg.Verify() {
		return relayer.RelayerSetUpdateClaimMsg{}, fmt.Errorf("invalid RelayerSetUpdateClaimMsg data")
	}

	l.logger.Info("Parsed RelayerSetUpdatedEvent", map[string]any{
		"eventNonce":      eventNonce,
		"relayerSetNonce": relayerSetNonce,
		"members":         members,
		"powers":          powersRaw,
		"relayerAddress":  msg.Hex(),
	})

	return claimMsg, nil
}

// parseTransactionBatchExecutedEvent 解析 TransactionBatchExecutedEvent
func (l *EventListener) parseTransactionBatchExecutedEvent(rawLog types.Log) (relayer.OutgoingBatchClaimMsg, error) {
	if rawLog.Topics[0] != TransactionBatchExecutedSignature {
		return relayer.OutgoingBatchClaimMsg{}, fmt.Errorf("unexpected event topic %s for TransactionBatchExecutedEvent", rawLog.Topics[0].Hex())
	}

	if len(rawLog.Topics) < 3 {
		return relayer.OutgoingBatchClaimMsg{}, fmt.Errorf("invalid TransactionBatchExecutedEvent: not enough topics")
	}

	batchNonce := new(big.Int).SetBytes(rawLog.Topics[1].Bytes()).Uint64()
	tokenContract := common.BytesToAddress(rawLog.Topics[2].Bytes()).Hex()

	// 解析非索引字段: _eventNonce
	event := l.client.contract.ABI.Events["TransactionBatchExecutedEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(rawLog.Data)
	if err != nil {
		return relayer.OutgoingBatchClaimMsg{}, fmt.Errorf("failed to unpack TransactionBatchExecutedEvent data: %w", err)
	}

	eventNonce := values[0].(*big.Int).Uint64()

	// 获取交易发送者作为 relayer_address
	tx, _, err := l.client.client.TransactionByHash(context.Background(), rawLog.TxHash)
	if err != nil {
		return relayer.OutgoingBatchClaimMsg{}, fmt.Errorf("failed to get transaction: %w", err)
	}

	sender, err := l.client.client.TransactionSender(context.Background(), tx, rawLog.BlockHash, rawLog.TxIndex)
	if err != nil {
		return relayer.OutgoingBatchClaimMsg{}, fmt.Errorf("failed to get transaction sender: %w", err)
	}

	claimMsg := relayer.OutgoingBatchClaimMsg{
		BaseMsg: relayer.BaseMessage{
			Network: l.client.Name(),
			Height:  rawLog.BlockNumber,
			TxHash:  rawLog.TxHash.Hex(),
		},
		ChainName:      l.client.Name(),
		BlockHeight:    rawLog.BlockNumber,
		TokenContract:  tokenContract,
		EventNonce:     eventNonce,
		BatchNonce:     batchNonce,
		RelayerAddress: sender.Hex(),
	}

	if !claimMsg.Verify() {
		return relayer.OutgoingBatchClaimMsg{}, fmt.Errorf("invalid OutgoingBatchClaimMsg data")
	}

	l.logger.Info("Parsed TransactionBatchExecutedEvent", map[string]any{
		"batchNonce":     batchNonce,
		"tokenContract":  tokenContract,
		"eventNonce":     eventNonce,
		"blockHeight":    rawLog.BlockNumber,
		"relayerAddress": sender.Hex(),
	})

	return claimMsg, nil
}
