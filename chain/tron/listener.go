package tron

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
)

// Event topic signatures
var (
	AddBridgeTokenTopic = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
	SendToMeEventTopic  = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,string,uint256,uint256)"))
)

// EventListener 实现 relay.Listener 接口，监听 Tron 链上的跨链事件
type EventListener struct {
	client       *Client
	contractAddr string
	contractABI  abi.ABI
	errCh        chan error
	logger       log.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	currentHeight atomic.Int64
	pollInterval  time.Duration
}

// NewEventListener 创建新的 Tron 事件监听器
func NewEventListener(client *Client, contractAddress string) *EventListener {
	return &EventListener{
		client:       client,
		contractAddr: contractAddress,
		logger:       *log.WithComponent("tron-listener"),
		pollInterval: 3 * time.Second, // 波场出块时间约3秒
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
	l.currentHeight.Store(fromHeight.Int64())

	// 启动轮询循环
	l.wg.Add(1)
	go l.pollLoop(msgChan)

	l.logger.Info("Tron EventListener started", map[string]any{
		"fromHeight":   fromHeight.String(),
		"pollInterval": l.pollInterval.String(),
	})

	return nil
}

// Stop 停止监听
func (l *EventListener) Stop() error {
	if l.cancel != nil {
		l.cancel()
	}
	l.wg.Wait()

	l.logger.Info("Tron EventListener stopped")
	return nil
}

// Health 返回监听器健康状态
func (l *EventListener) Health() (*relay.ListenerHealth, error) {
	height := l.currentHeight.Load()

	return &relay.ListenerHealth{
		ChainID:       l.client.chainID,
		CurrentHeight: big.NewInt(height),
		IsHealthy:     true,
		Error:         nil,
	}, nil
}

// pollLoop 轮询区块并解析事件
func (l *EventListener) pollLoop(msgChan chan<- relay.Message) {
	defer l.wg.Done()

	ticker := time.NewTicker(l.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-l.ctx.Done():
			l.logger.Debug("Stopping Tron event polling")
			return

		case <-ticker.C:
			height := l.currentHeight.Load()
			if err := l.processBlock(height, msgChan); err != nil {
				l.logger.Debug("Failed to process block", map[string]any{
					"height": height,
					"error":  err,
				})
				l.errCh <- fmt.Errorf("tron listener: failed to process block %d: %w", height, err)
				continue
			}

			// 成功处理，增加高度
			l.currentHeight.Add(1)
		}
	}
}

// CallContract 调用合约查询方法
// func (c *Client) CallContract(ctx context.Context, fromAddress address.Address, methodName string, args ...interface{}) ([]interface{}, error) {
// 	data, err := c.contractABI.Pack(methodName, args...)
// 	if err != nil {
// 		return nil, fmt.Errorf("failed to pack arguments: %w", err)
// 	}
// 	contractAddress, err := address.Base58ToAddress(c.contractAddress)
// 	if err != nil {
// 		return nil, fmt.Errorf("invalid contract address: %w", err)
// 	}
// 	contractCall := &core.TriggerSmartContract{
// 		OwnerAddress:    fromAddress,
// 		ContractAddress: contractAddress,
// 		Data:            data,
// 	}
// 	// 查询合约
// 	result, err := c.client.Client.TriggerConstantContract(ctx, contractCall)
// 	if err != nil {
// 		return nil, fmt.Errorf("failed to trigger constant contract: %w", err)
// 	}
// 	if len(result.GetConstantResult()) == 0 {
// 		return nil, nil
// 	}
// 	// 解码返回结果
// 	return c.contractABI.Unpack(methodName, result.GetConstantResult()[0])
// }

// processBlock 处理单个区块
func (l *EventListener) processBlock(height int64, msgChan chan<- relay.Message) error {
	block, err := l.client.client.GetBlockByNum(height)
	if err != nil {
		return fmt.Errorf("failed to get block %d: %w", height, err)
	}

	// 解析区块中的所有交易日志
	for _, tx := range block.Transactions {
		if tx.GetLogs() == nil {
			continue
		}

		for _, log := range tx.GetLogs() {
			msg, err := l.parseEvent(log)
			if err != nil {
				l.logger.Error("Failed to parse log", map[string]any{
					"block": getHeight(block),
					"error": err,
				})
				continue
			}

			// 如果解析成功且消息不为空，推送消息
			if msg != nil {
				select {
				case msgChan <- msg:
				case <-l.ctx.Done():
					return l.ctx.Err()
				}
			}
		}
	}

	return nil
}

// parseEvent 解析事件日志为消息
func (l *EventListener) parseEvent(txLog *core.TransactionInfo_Log) (relay.Message, error) {
	// 检查是否是目标合约的事件
	if !strings.EqualFold(common.BytesToAddress(txLog.Address).Hex(), l.contractAddr) {
		return nil, nil
	}

	// 检查是否有 topic
	if len(txLog.Topics) == 0 {
		return nil, nil
	}

	// 解析 topic
	topic := common.BytesToHash(txLog.Topics[0])
	switch topic {
	case AddBridgeTokenTopic:
		return l.parseAddBridgeTokenEvent(txLog)
	case SendToMeEventTopic:
		return l.parseSendToMeEvent(txLog)
	default:
		// 不是目标事件，忽略
		return nil, nil
	}
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent 事件
func (l *EventListener) parseAddBridgeTokenEvent(txLog *core.TransactionInfo_Log) (relay.Message, error) {
	if len(txLog.Topics) < 2 {
		return nil, fmt.Errorf("invalid AddBridgeTokenEvent: not enough topics")
	}

	event := l.contractABI.Events["AddBridgeTokenEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack AddBridgeTokenEvent data: %w", err)
	}

	rawMsg := &relay.AddTokenMsg{
		TokenContract: common.BytesToAddress(txLog.Topics[1][12:]).Hex(),
		Name:          values[0].(string),
		Symbol:        values[1].(string),
		Decimals:      values[2].(uint8),
		EventNonce:    values[3].(*big.Int),
	}

	l.logger.Info("Received AddBridgeToken event", map[string]any{
		"token":    rawMsg.TokenContract,
		"name":     rawMsg.Name,
		"symbol":   rawMsg.Symbol,
		"decimals": rawMsg.Decimals,
		"nonce":    rawMsg.EventNonce.String(),
	})

	return rawMsg, nil
}

// parseSendToMeEvent 解析 SendToMeEvent 事件
func (l *EventListener) parseSendToMeEvent(txLog *core.TransactionInfo_Log) (relay.Message, error) {
	if len(txLog.Topics) < 4 {
		return nil, fmt.Errorf("invalid SendToMeEvent: not enough topics")
	}

	event := l.contractABI.Events["SendToMeEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack SendToMeEvent data: %w", err)
	}

	rawMsg := &relay.SendInMsg{
		TokenContract: common.BytesToAddress(txLog.Topics[1]).Hex(),
		Sender:        common.BytesToAddress(txLog.Topics[2]).Hex(),
		Receiver:      common.BytesToHash(txLog.Topics[3]).Hex(),
		Amount:        values[0].(*big.Int).String(),
		EventNonce:    values[1].(*big.Int),
	}

	l.logger.Info("Received SendToMe event", map[string]any{
		"token":    rawMsg.TokenContract,
		"sender":   rawMsg.Sender,
		"receiver": rawMsg.Receiver,
		"amount":   rawMsg.Amount,
		"nonce":    rawMsg.EventNonce.String(),
	})

	return rawMsg, nil
}
