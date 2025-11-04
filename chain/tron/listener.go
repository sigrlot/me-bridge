package tron

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
)

// Event topic signatures
var (
	AddBridgeTokenTopic = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
	SendToMeEventTopic  = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,string,uint256,uint256)"))
)

// EventListener 实现 relayer.Listener 接口，监听 Tron 链上的跨链事件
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

// NewEventListener 创建新的 Tron 事件监听器
func NewEventListener(client *Client, contract string, confirmBlocks uint64) *EventListener {
	status := &relayer.ListenerStatus{
		Name: client.Name() + "-listener",
	}
	status.Height.Store(0)
	status.EventNonce.Store(0)
	status.IsRunning.Store(false)

	return &EventListener{
		client:        client,
		contract:      NewContract(contract, DefaultContractABI),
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

	l.logger.Info("Tron EventListener closed")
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

	l.logger.Info("Tron EventListener started", map[string]any{
		"fromHeight": fromHeight,
	})

	return nil
}

// parseLoop 解析区块并提取跨链事件
func (l *EventListener) parseLoop(ctx context.Context, msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(3 * time.Second) // Tron 出块时间约 3 秒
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
				msgs, err := l.parseBlock(ctx, int64(parseHeight))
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
						l.logger.Warn("Error channel is full, dropping error", map[string]any{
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

// parseBlock 解析单个区块
func (l *EventListener) parseBlock(ctx context.Context, height int64) ([]relayer.Message, error) {
	msgs := []relayer.Message{}

	block, err := l.client.client.GetBlockByNum(height)
	if err != nil {
		return nil, fmt.Errorf("failed to get block %d: %w", height, err)
	}

	blockHeight := uint64(height)

	// 解析区块中的所有交易日志
	for _, tx := range block.Transactions {
		if tx.GetLogs() == nil {
			continue
		}

		for _, txLog := range tx.GetLogs() {
			msg, err := l.parseEventWithHeight(txLog, blockHeight)
			if err != nil {
				l.logger.Error("Failed to parse log", map[string]any{
					"block": height,
					"error": err,
				})
				return nil, fmt.Errorf("parse event failed: %w", err)
			}

			// 如果解析成功且消息不为空，添加到消息列表
			if msg != nil {
				msgs = append(msgs, msg)
			}
		}
	}

	if len(msgs) > 0 {
		l.logger.Info("Found events", map[string]any{
			"height": height,
			"count":  len(msgs),
		})
	}

	return msgs, nil
}

// parseEventWithHeight 解析事件日志为消息（带区块高度）
func (l *EventListener) parseEventWithHeight(txLog *core.TransactionInfo_Log, blockHeight uint64) (relayer.Message, error) {
	// 检查是否是目标合约的事件
	if !strings.EqualFold(common.BytesToAddress(txLog.Address).Hex(), l.contract.Address) {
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
		return l.parseAddBridgeTokenEvent(txLog, blockHeight)
	case SendToMeEventTopic:
		return l.parseSendToMeEvent(txLog, blockHeight)
	default:
		// 不是目标事件，忽略
		return nil, nil
	}
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent 事件
func (l *EventListener) parseAddBridgeTokenEvent(txLog *core.TransactionInfo_Log, blockHeight uint64) (relayer.Message, error) {
	if len(txLog.Topics) < 2 {
		return nil, fmt.Errorf("invalid AddBridgeTokenEvent: not enough topics")
	}

	event := l.contract.ABI.Events["AddBridgeTokenEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack AddBridgeTokenEvent data: %w", err)
	}

	tokenContract := common.BytesToAddress(txLog.Topics[1][12:]).Hex()
	name := values[0].(string)
	symbol := values[1].(string)
	decimals := uint64(values[2].(uint8))
	eventNonce := values[3].(*big.Int).Uint64()

	msg := relayer.AddBridgeTokenMsg{
		Network:       l.client.Name(),
		TokenContract: tokenContract,
		BlockHeight:   blockHeight,
		Name:          name,
		Symbol:        symbol,
		Decimals:      decimals,
		EventNonce:    eventNonce,
	}
	if !msg.Verify() {
		return relayer.AddBridgeTokenMsg{}, fmt.Errorf("invalid AddBridgeTokenMsg data")
	}

	l.logger.Info("Parsed AddBridgeTokenEvent", map[string]any{
		"token":    tokenContract,
		"name":     name,
		"symbol":   symbol,
		"decimals": decimals,
		"nonce":    eventNonce,
	})

	return msg, nil
}

// parseSendToMeEvent 解析 SendToMeEvent 事件
func (l *EventListener) parseSendToMeEvent(txLog *core.TransactionInfo_Log, blockHeight uint64) (relayer.Message, error) {
	if len(txLog.Topics) < 4 {
		return nil, fmt.Errorf("invalid SendToMeEvent: not enough topics")
	}

	event := l.contract.ABI.Events["SendToMeEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack SendToMeEvent data: %w", err)
	}

	tokenContract := common.BytesToAddress(txLog.Topics[1]).Hex()
	sender := common.BytesToAddress(txLog.Topics[2]).Hex()
	receiver := common.BytesToHash(txLog.Topics[3]).Hex()
	amount := values[0].(*big.Int).String()
	eventNonce := values[1].(*big.Int).Uint64()

	msg := relayer.SendToMeMsg{
		Network:       l.client.Name(),
		TokenContract: tokenContract,
		BlockHeight:   blockHeight,
		Sender:        sender,
		Receiver:      receiver,
		Amount:        amount,
		EventNonce:    eventNonce,
	}
	if !msg.Verify() {
		return relayer.SendToMeMsg{}, fmt.Errorf("invalid SendToMeMsg data")
	}

	l.logger.Info("Parsed SendToMeEvent", map[string]any{
		"token":    tokenContract,
		"sender":   sender,
		"receiver": receiver,
		"amount":   amount,
		"nonce":    eventNonce,
	})

	return msg, nil
}
