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
	AddBridgeTokenSignature = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
	SendToMeSignature       = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,bytes32,bytes32,uint256,uint256)"))
)

// BSC 事件订阅主题
var EventTopics = [][]common.Hash{
	{SendToMeSignature, AddBridgeTokenSignature},
}

// EventListener 实现 relayer.Listener 接口，监听 BSC 链上的跨链事件
type EventListener struct {
	client        *Client
	contract      *Contract
	confirmBlocks uint64 // 确认区块数
	status        *relayer.ListenerStatus

	errCh  chan error
	logger *log.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewEventListener 创建新的 BSC 事件监听器
func NewEventListener(client *Client, contractAddress string, confirmBlocks uint64) *EventListener {
	status := &relayer.ListenerStatus{
		Name: client.Name() + "-listener",
	}
	status.Height.Store(0)
	status.EventNonce.Store(0)
	status.IsRunning.Store(false)

	return &EventListener{
		client:        client,
		contract:      NewContract(contractAddress, DefaultContractABI),
		confirmBlocks: confirmBlocks,
		status:        status,
		logger:        log.WithComponent(client.Name() + "-listener"),
	}
}

// Init 初始化监听器
func (l *EventListener) Init(errCh chan error) error {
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
func (l *EventListener) Subscribe(ctx context.Context, fromHeight uint64, msgChan chan<- relayer.Message) error {
	l.ctx, l.cancel = context.WithCancel(ctx)

	// 更新状态
	l.status.Height.Store(fromHeight)
	l.status.IsRunning.Store(true)

	// 启动解析循环
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		defer l.status.IsRunning.Store(false)

		l.parseLoop(l.ctx, msgChan)
	}()

	l.logger.Info("BSC EventListener started", map[string]any{
		"fromHeight": fromHeight,
	})

	return nil
}

// parseLoop 解析区块并提取跨链事件
func (l *EventListener) parseLoop(ctx context.Context, msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(3 * time.Second) // BSC 出块时间约 3 秒
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			l.logger.Info("parseLoop stopped", map[string]any{
				"reason": ctx.Err(),
				"height": l.status.Height.Load(),
			})
			return

		case <-ticker.C:
			latestHeight := l.client.LatestHeight()
			parseHeight := l.status.Height.Load()

			// 解析所有待处理区块
			for parseHeight <= latestHeight-l.confirmBlocks {
				// 过程中响应退出信号
				select {
				case <-ctx.Done():
					return
				default:
				}

				// 解析单个区块
				msgs, err := l.parseBlock(ctx, parseHeight)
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
					case <-ctx.Done():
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
func (l *EventListener) parseBlock(ctx context.Context, height uint64) ([]relayer.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, l.client.timeout)
	defer cancel()

	msgs := []relayer.Message{}

	h := new(big.Int).SetUint64(height)
	query := ethereum.FilterQuery{
		FromBlock: h,
		ToBlock:   h,
		Addresses: []common.Address{common.HexToAddress(l.contract.Address)},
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
	event := l.contract.ABI.Events["AddBridgeTokenEvent"]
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

	event := l.contract.ABI.Events["SendToMeEvent"]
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
