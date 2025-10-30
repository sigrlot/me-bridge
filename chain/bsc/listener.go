package bsc

import (
	"context"
	"fmt"
	"math/big"
	"sync"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/st-chain/me-bridge-contract/abigen/eth"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
)

// Event signatures
var (
	AddBridgeTokenSignature = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
	SendToMeSignature       = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,bytes32,bytes32,uint256,uint256)"))
)

// BSC 跨入事件订阅主题
var EventTopics = [][]common.Hash{
	{SendToMeSignature, AddBridgeTokenSignature},
}

// EventListener 实现 relayer.Listener 接口，监听 BSC 链上的跨链事件
type EventListener struct {
	client          *Client
	contract        *eth.BridgeLogicETH
	contractAddress string
	contractABI     abi.ABI
	errCh           chan error
	logger          *log.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.RWMutex
}

// NewEventListener 创建新的 BSC 事件监听器
func NewEventListener(client *Client, contractAddress string) *EventListener {
	return &EventListener{
		client:          client,
		contractAddress: contractAddress,
		logger:          log.WithComponent("bsc-listener"),
	}
}

// Init 初始化监听器
func (l *EventListener) Init(errCh chan error) error {
	l.ctx, l.cancel = context.WithCancel(context.Background())
	l.errCh = errCh

	return nil
}

// Subscribe 开始监听事件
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

	if err := l.filterHistoricalEvents(fromHeight, curHeight, msgChan); err != nil {
		return fmt.Errorf("failed to filter historical events: %w", err)
	}

	l.logger.Info("BSC EventListener started", map[string]any{
		"fromHeight": fromHeight.String(),
		"curHeight":  curHeight.String(),
	})

	return nil
}

// Stop 停止监听
func (l *EventListener) Stop() error {
	if l.cancel != nil {
		l.cancel()
	}
	l.wg.Wait()

	l.logger.Info("BSC EventListener stopped")
	return nil
}

// Status 返回监听器状态
func (l *EventListener) Status() (*relayer.ListenerStatus, error) {
	return &relayer.ListenerStatus{
		Name:       l.client.Name() + "-listener",
		Height:     big.NewInt(0), // TODO: 实现当前监听高度
		EventNonce: 0,             // TODO: 实现当前处理的消息 nonce
		IsRunning:  true,
	}, nil
}

// subscribeNewEvents 订阅新的跨链事件
func (l *EventListener) subscribeNewEvents(msgChan chan<- relayer.Message) error {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	query := ethereum.FilterQuery{
		Addresses: []common.Address{common.HexToAddress(l.contractAddress)},
		Topics:    EventTopics,
	}

	rawLogs := make(chan types.Log)
	sub, err := l.client.wsClient.SubscribeFilterLogs(ctx, query, rawLogs)
	if err != nil {
		l.logger.Error("Failed to subscribe to relay logs", map[string]any{
			"address": l.contractAddress,
			"wsurl":   l.client.wsURI,
			"error":   err,
		})
		return err
	}

	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		defer sub.Unsubscribe()

		for {
			select {
			case err := <-sub.Err():
				l.logger.Error("Relay log subscription error", map[string]any{
					"address": l.contractAddress,
					"wsurl":   l.client.wsURI,
					"error":   err,
				})
				// 订阅出错，停止监听器
				return

			case rawLog := <-rawLogs:
				msg, err := l.parseEvent(rawLog)
				if err != nil {
					l.logger.Error("Failed to parse relay log", map[string]any{
						"log":   rawLog,
						"error": err,
					})
					l.errCh <- fmt.Errorf("failed to parse relay log: %w", err)

					continue
				}

				// 推送消息
				select {
				case msgChan <- msg:
				case <-l.ctx.Done():
					return
				}

			case <-l.ctx.Done():
				l.logger.Info("Event subscription stopped by context cancellation")
				return
			}
		}
	}()

	return nil
}

// filterHistoricalEvents 获取历史事件
func (l *EventListener) filterHistoricalEvents(fromHeight, toHeight *big.Int, msgChan chan<- relayer.Message) error {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	query := ethereum.FilterQuery{
		FromBlock: fromHeight,
		ToBlock:   toHeight,
		Addresses: []common.Address{common.HexToAddress(l.contractAddress)},
		Topics:    EventTopics,
	}

	rawLogs, err := l.client.client.FilterLogs(ctx, query)
	if err != nil {
		return err
	}

	l.logger.Info("Filtering historical events", map[string]any{
		"fromHeight": fromHeight.String(),
		"toHeight":   toHeight.String(),
		"count":      len(rawLogs),
	})

	for _, rawLog := range rawLogs {
		msg, err := l.parseEvent(rawLog)
		if err != nil {
			return err
		}

		select {
		case msgChan <- msg:
		case <-l.ctx.Done():
			return l.ctx.Err()
		}
	}

	return nil
}

// parseEvent 解析事件日志为消息
func (l *EventListener) parseEvent(log types.Log) (relayer.Message, error) {
	// 校验事件签名
	switch log.Topics[0] {
	case AddBridgeTokenSignature:
		return l.parseAddBridgeTokenEvent(log)
	case SendToMeSignature:
		return l.parseSendToMeEvent(log)
	default:
		l.logger.Error("Unexpected event topic", map[string]any{
			"address": log.Address.Hex(),
			"block":   log.BlockNumber,
			"txHash":  log.TxHash.Hex(),
			"topic":   log.Topics[0].Hex(),
		})
		return nil, fmt.Errorf("unexpected event topic %s", log.Topics[0].Hex())
	}
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent
func (l *EventListener) parseAddBridgeTokenEvent(log types.Log) (relayer.AddBridgeTokenMsg, error) {
	if log.Topics[0] != AddBridgeTokenSignature {
		return relayer.AddBridgeTokenMsg{}, fmt.Errorf("unexpected event topic for AddBridgeTokenEvent")
	}

	if len(log.Topics) < 2 {
		return relayer.AddBridgeTokenMsg{}, fmt.Errorf("invalid AddBridgeTokenEvent: not enough topics")
	}

	tokenContract := common.BytesToAddress(log.Topics[1].Bytes()).Hex()
	event := l.contractABI.Events["AddBridgeTokenEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(log.Data)
	if err != nil {
		return relayer.AddBridgeTokenMsg{}, fmt.Errorf("failed to unpack AddBridgeTokenEvent data: %w", err)
	}

	l.logger.Info("Parsed AddBridgeTokenEvent", map[string]any{
		"token":    tokenContract,
		"name":     values[0].(string),
		"symbol":   values[1].(string),
		"decimals": values[2].(uint64),
		"nonce":    values[3].(*big.Int).String(),
	})

	return relayer.AddBridgeTokenMsg{
		ChainName:     l.client.Name(),
		TokenContract: tokenContract,
		BlockHeight:   log.BlockNumber,
		Name:          values[0].(string),
		Symbol:        values[1].(string),
		Decimals:      values[2].(uint64),
		EventNonce:    values[3].(uint64),
	}, nil
}

// parseSendToMeEvent 解析 SendToMeEvent
func (l *EventListener) parseSendToMeEvent(log types.Log) (relayer.SendToMeMsg, error) {
	if log.Topics[0] != SendToMeSignature {
		return relayer.SendToMeMsg{}, fmt.Errorf("unexpected event topic %s for SendToMeEvent", log.Topics[0].Hex())
	}

	event := l.contractABI.Events["SendToMeEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(log.Data)
	if err != nil {
		return relayer.SendToMeMsg{}, fmt.Errorf("failed to unpack SendToMeEvent data: %w", err)
	}

	tokenContract := common.BytesToAddress(log.Topics[1].Bytes()).Hex()
	sender := common.BytesToAddress(log.Topics[2].Bytes()).Hex()
	receiver := common.BytesToAddress(log.Topics[3].Bytes()).Hex()
	amount := values[0].(*big.Int)
	nonce := values[1].(uint64)

	l.logger.Info("Parsed SendToMeEvent", map[string]any{
		"token":    tokenContract,
		"sender":   sender,
		"receiver": receiver,
		"amount":   amount.String(),
		"nonce":    nonce,
	})

	return relayer.SendToMeMsg{
		ChainName:     l.client.Name(),
		TokenContract: tokenContract,
		BlockHeight:   log.BlockNumber,
		Sender:        sender,
		Receiver:      receiver,
		Amount:        amount.String(),
		EventNonce:    nonce,
	}, nil
}
