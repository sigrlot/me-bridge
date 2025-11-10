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
	"github.com/fbsobreira/gotron-sdk/pkg/proto/api"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
)

// Event topic signatures
var (
	AddBridgeTokenTopic           = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
	SendToMeEventTopic            = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,string,uint256,uint256)"))
	RelayerSetUpdatedTopic        = crypto.Keccak256Hash([]byte("RelayerSetUpdatedEvent(uint256,uint256,address[],uint256[])"))
	TransactionBatchExecutedTopic = crypto.Keccak256Hash([]byte("TransactionBatchExecutedEvent(uint256,address,uint256)"))
)

// EventListener 实现 relayer.Listener 接口，监听 Tron 链上的跨链事件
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

// NewEventListener 创建新的 Tron 事件监听器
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

	l.logger.Info("Tron EventListener closed")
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

	l.logger.Info("Tron EventListener started", map[string]any{
		"fromHeight": fromHeight,
	})

	return nil
}

// parseLoop 解析区块并提取跨链事件
func (l *EventListener) parseLoop(msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(3 * time.Second) // Tron 出块时间约 3 秒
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
				msgs, err := l.parseBlock(int64(parseHeight))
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
func (l *EventListener) parseBlock(height int64) ([]relayer.Message, error) {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	msgs := []relayer.Message{}

	// 获取区块信息
	block, err := l.client.client.GetBlockByNum2(ctx, &api.NumberMessage{Num: height})
	if err != nil {
		return nil, fmt.Errorf("failed to get block %d: %w", height, err)
	}

	blockHeight := uint64(height)

	// 解析区块中的所有交易
	for _, tx := range block.Transactions {
		// 获取交易信息（包含日志）
		txInfo, err := l.client.client.GetTransactionInfoById(ctx, &api.BytesMessage{Value: tx.GetTxid()})
		if err != nil {
			return nil, fmt.Errorf("failed to get transaction info for tx %x: %w", tx.GetTxid(), err)
		}

		// 解析交易日志
		for _, txLog := range txInfo.Log {
			msg, err := l.parseEventWithHeight(txLog, blockHeight, tx)
			if err != nil {
				l.logger.Error("Failed to parse log", map[string]any{
					"block": height,
					"txid":  fmt.Sprintf("%x", tx.GetTxid()),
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
func (l *EventListener) parseEventWithHeight(txLog *core.TransactionInfo_Log, blockHeight uint64, tx *api.TransactionExtention) (relayer.Message, error) {
	// 检查是否是目标合约的事件
	if !strings.EqualFold(common.BytesToAddress(txLog.Address).Hex(), l.client.contract.Address) {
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
	case RelayerSetUpdatedTopic:
		return l.parseRelayerSetUpdatedEvent(txLog, blockHeight, tx)
	case TransactionBatchExecutedTopic:
		return l.parseTransactionBatchExecutedEvent(txLog, blockHeight, tx)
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

	contract := l.client.contract
	event := contract.ABI.Events["AddBridgeTokenEvent"]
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

	contract := l.client.contract
	event := contract.ABI.Events["SendToMeEvent"]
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

// parseRelayerSetUpdatedEvent 解析 RelayerSetUpdatedEvent 事件
func (l *EventListener) parseRelayerSetUpdatedEvent(txLog *core.TransactionInfo_Log, blockHeight uint64, tx *api.TransactionExtention) (relayer.Message, error) {
	if len(txLog.Topics) < 2 {
		return nil, fmt.Errorf("invalid RelayerSetUpdatedEvent: not enough topics")
	}

	// Topics[1] 是 indexed _newRelayerSetNonce
	relayerSetNonce := new(big.Int).SetBytes(txLog.Topics[1]).Uint64()

	// 解析非索引字段: _eventNonce, _relayers, _powers
	contract := l.client.contract
	event := contract.ABI.Events["RelayerSetUpdatedEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack RelayerSetUpdatedEvent data: %w", err)
	}

	eventNonce := values[0].(*big.Int).Uint64()
	relayersRaw := values[1].([]common.Address)
	powersRaw := values[2].([]*big.Int)

	// 转换地址数组
	members := make([]string, len(relayersRaw))
	for i, addr := range relayersRaw {
		members[i] = addr.Hex()
	}

	// 获取交易发送者地址
	// Tron 交易的 owner_address 在 raw_data.contract[0].parameter.owner_address
	var relayerAddress string
	if tx.Transaction != nil && tx.Transaction.RawData != nil && len(tx.Transaction.RawData.Contract) > 0 {
		ownerAddr := tx.Transaction.RawData.Contract[0].Parameter.GetValue()
		// Tron 地址需要特殊处理，这里简化处理
		relayerAddress = common.BytesToAddress(ownerAddr).Hex()
	}

	claimMsg := relayer.RelayerSetUpdateClaimMsg{
		BaseMsg: relayer.BaseMessage{
			Network: l.client.Name(),
			Height:  blockHeight,
			TxHash:  fmt.Sprintf("%x", tx.GetTxid()),
		},
		ChainName:       l.client.Name(),
		EventNonce:      eventNonce,
		RelayerSetNonce: relayerSetNonce,
		Members:         members,
		RelayerAddress:  relayerAddress,
	}

	if !claimMsg.Verify() {
		return relayer.RelayerSetUpdateClaimMsg{}, fmt.Errorf("invalid RelayerSetUpdateClaimMsg data")
	}

	l.logger.Info("Parsed RelayerSetUpdatedEvent", map[string]any{
		"eventNonce":      eventNonce,
		"relayerSetNonce": relayerSetNonce,
		"members":         members,
		"powers":          powersRaw,
		"relayerAddress":  relayerAddress,
	})

	return claimMsg, nil
}

// parseTransactionBatchExecutedEvent 解析 TransactionBatchExecutedEvent 事件
func (l *EventListener) parseTransactionBatchExecutedEvent(txLog *core.TransactionInfo_Log, blockHeight uint64, tx *api.TransactionExtention) (relayer.Message, error) {
	if len(txLog.Topics) < 3 {
		return nil, fmt.Errorf("invalid TransactionBatchExecutedEvent: not enough topics")
	}

	// Topics[1] 是 indexed _batchNonce
	batchNonce := new(big.Int).SetBytes(txLog.Topics[1]).Uint64()

	// Topics[2] 是 indexed _token
	tokenContract := common.BytesToAddress(txLog.Topics[2]).Hex()

	// 解析非索引字段: _eventNonce
	contract := l.client.contract
	event := contract.ABI.Events["TransactionBatchExecutedEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack TransactionBatchExecutedEvent data: %w", err)
	}

	eventNonce := values[0].(*big.Int).Uint64()

	// 获取交易发送者地址
	var relayerAddress string
	if tx.Transaction != nil && tx.Transaction.RawData != nil && len(tx.Transaction.RawData.Contract) > 0 {
		ownerAddr := tx.Transaction.RawData.Contract[0].Parameter.GetValue()
		relayerAddress = common.BytesToAddress(ownerAddr).Hex()
	}

	claimMsg := relayer.OutgoingBatchClaimMsg{
		BaseMsg: relayer.BaseMessage{
			Network: l.client.Name(),
			Height:  blockHeight,
			TxHash:  fmt.Sprintf("%x", tx.GetTxid()),
		},
		ChainName:      l.client.Name(),
		BlockHeight:    blockHeight,
		TokenContract:  tokenContract,
		EventNonce:     eventNonce,
		BatchNonce:     batchNonce,
		RelayerAddress: relayerAddress,
	}

	if !claimMsg.Verify() {
		return relayer.OutgoingBatchClaimMsg{}, fmt.Errorf("invalid OutgoingBatchClaimMsg data")
	}

	l.logger.Info("Parsed TransactionBatchExecutedEvent", map[string]any{
		"batchNonce":     batchNonce,
		"tokenContract":  tokenContract,
		"eventNonce":     eventNonce,
		"blockHeight":    blockHeight,
		"relayerAddress": relayerAddress,
	})

	return claimMsg, nil
}
