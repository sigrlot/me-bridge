package meta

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
	"github.com/st-chain/me-bridge/relay"
)

// Event signatures
var (
	SendToMeEventSignature  = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,bytes32,bytes32,uint256,uint256)"))
	AddBridgeTokenSignature = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
)

// BSC 跨入事件订阅主题
var EventTopics = [][]common.Hash{
	{SendToMeEventSignature, AddBridgeTokenSignature},
}

// EventListener 实现 relay.Listener 接口，监听 BSC 链上的跨链事件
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

	currentHeight *big.Int
	mu            sync.RWMutex
}

// NewEventListener 创建新的 BSC 事件监听器
func NewEventListener(client *Client, contractAddress string) *EventListener {
	return &EventListener{
		client:          client,
		contractAddress: contractAddress,
		logger:          log.WithComponent("bsc-listener"),
		currentHeight:   big.NewInt(0),
	}
}

// Start 准备监听
func (l *EventListener) Start(errCh chan error) error {
	l.ctx, l.cancel = context.WithCancel(context.Background())
	l.errCh = errCh

	return nil
}

// Subscribe 开始监听事件
func (l *EventListener) Subscribe(ctx context.Context, fromHeight *big.Int, msgChan chan<- relay.Message) error {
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

	l.setCurrentHeight(curHeight)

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

// Health 返回监听器健康状态
func (l *EventListener) Health() (*relay.ListenerHealth, error) {
	height := l.getCurrentHeight()

	return &relay.ListenerHealth{
		ChainID:       l.client.chainID,
		CurrentHeight: height,
		IsHealthy:     true,
		Error:         nil,
	}, nil
}

// subscribeNewEvents 订阅新的跨链事件
func (l *EventListener) subscribeNewEvents(msgChan chan<- relay.Message) error {
	query := ethereum.FilterQuery{
		Addresses: []common.Address{common.HexToAddress(l.contractAddress)},
		Topics:    EventTopics,
	}

	rawLogs := make(chan types.Log)
	sub, err := l.client.wsClient.SubscribeFilterLogs(l.ctx, query, rawLogs)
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

				// 更新当前高度
				l.setCurrentHeight(new(big.Int).SetUint64(rawLog.BlockNumber))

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
func (l *EventListener) filterHistoricalEvents(fromHeight, toHeight *big.Int, msgChan chan<- relay.Message) error {
	query := ethereum.FilterQuery{
		FromBlock: fromHeight,
		ToBlock:   toHeight,
		Addresses: []common.Address{common.HexToAddress(l.contractAddress)},
		Topics:    EventTopics,
	}

	rawLogs, err := l.client.client.FilterLogs(context.Background(), query)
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
func (l *EventListener) parseEvent(log types.Log) (relay.Message, error) {
	// 校验事件签名
	switch log.Topics[0] {
	case SendToMeEventSignature:
		return l.parseSendToMeEvent(log)
	case AddBridgeTokenSignature:
		return l.parseAddBridgeTokenEvent(log)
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

// parseSendToMeEvent 解析 SendToMeEvent
func (l *EventListener) parseSendToMeEvent(log types.Log) (relay.SendInMsg, error) {
	if log.Topics[0] != SendToMeEventSignature {
		return relay.SendInMsg{}, fmt.Errorf("unexpected event topic %s for SendToMeEvent", log.Topics[0].Hex())
	}

	event := l.contractABI.Events["SendToMeEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(log.Data)
	if err != nil {
		return relay.SendInMsg{}, fmt.Errorf("failed to unpack SendToMeEvent data: %w", err)
	}

	tokenContract := common.BytesToAddress(log.Topics[1].Bytes()).Hex()
	sender := common.BytesToAddress(log.Topics[2].Bytes()).Hex()
	receiver := common.BytesToAddress(log.Topics[3].Bytes()).Hex()
	amount := values[0].(*big.Int)
	nonce := values[1].(*big.Int)

	l.logger.Info("Parsed SendToMeEvent", map[string]any{
		"token":    tokenContract,
		"sender":   sender,
		"receiver": receiver,
		"amount":   amount.String(),
		"nonce":    nonce.String(),
	})

	return relay.SendInMsg{
		TokenContract: tokenContract,
		Sender:        sender,
		Receiver:      receiver,
		Amount:        amount.String(),
		EventNonce:    nonce,
	}, nil
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent
func (l *EventListener) parseAddBridgeTokenEvent(log types.Log) (relay.AddTokenMsg, error) {
	if log.Topics[0] != AddBridgeTokenSignature {
		return relay.AddTokenMsg{}, fmt.Errorf("unexpected event topic for AddBridgeTokenEvent")
	}

	if len(log.Topics) < 2 {
		return relay.AddTokenMsg{}, fmt.Errorf("invalid AddBridgeTokenEvent: not enough topics")
	}

	tokenContract := common.BytesToAddress(log.Topics[1].Bytes()).Hex()
	event := l.contractABI.Events["AddBridgeTokenEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(log.Data)
	if err != nil {
		return relay.AddTokenMsg{}, fmt.Errorf("failed to unpack AddBridgeTokenEvent data: %w", err)
	}

	l.logger.Info("Parsed AddBridgeTokenEvent", map[string]any{
		"token":    tokenContract,
		"name":     values[0].(string),
		"symbol":   values[1].(string),
		"decimals": values[2].(uint8),
		"nonce":    values[3].(*big.Int).String(),
	})

	return relay.AddTokenMsg{
		TokenContract: tokenContract,
		Name:          values[0].(string),
		Symbol:        values[1].(string),
		Decimals:      values[2].(uint8),
		EventNonce:    values[3].(*big.Int),
	}, nil
}

// setCurrentHeight 设置当前高度（线程安全）
func (l *EventListener) setCurrentHeight(height *big.Int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.currentHeight = new(big.Int).Set(height)
}

// getCurrentHeight 获取当前高度（线程安全）
func (l *EventListener) getCurrentHeight() *big.Int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return new(big.Int).Set(l.currentHeight)
}
