package bsc

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"github.com/cosmos/cosmos-sdk/types/bech32"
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
	SendToMeSignature                 = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,bytes32,uint256,uint256)"))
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
	confirmBlocks uint64        // 确认区块数
	parseInterval time.Duration // 区块解析间隔（毫秒）
	isIgnoreError bool          // 是否忽略事件解析过程中出现的错误，"true:忽略并继续运行", "false:失败并触发错误恢复机制"
	status        *relayer.ListenerStatus
	cachePath     string // 块高缓存文件路径

	errCh  chan error
	logger *log.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewEventListener 创建新的 BSC 事件监听器
func NewEventListener(client *Client, confirmBlocks uint64, parseInterval uint64, isIgnoreError bool) *EventListener {
	logger := log.WithComponent(fmt.Sprintf("bsc-listener(%s)", client.Name()))

	// 创建缓存文件
	// homeDir, _ := os.UserHomeDir()
	cachePath := filepath.Join(".relayer", "bsc-cache.json")
	dir := filepath.Dir(cachePath)
	os.MkdirAll(dir, 0o755)
	if _, err := os.Stat(cachePath); os.IsNotExist(err) {
		os.WriteFile(cachePath, []byte{}, 0o644)
		logger.Info("Created cache file", map[string]any{
			"path": cachePath,
		})
	}

	return &EventListener{
		client:        client,
		confirmBlocks: confirmBlocks,
		parseInterval: time.Duration(parseInterval) * time.Millisecond,
		isIgnoreError: isIgnoreError,
		cachePath:     cachePath,
		logger:        logger,
	}
} // Init 初始化监听器
func (l *EventListener) Init(errCh chan error) error {
	l.ctx, l.cancel = context.WithCancel(context.Background())
	l.status = &relayer.ListenerStatus{
		Name: l.client.Name() + "-listener",
	}
	l.errCh = errCh

	return nil
}

// Close 关闭监听器
func (l *EventListener) Close() error {
	l.logger.Debug("BSC EventListener closing")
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
	// 检查合约地址是否有效
	if l.client.contract.Address == "" {
		return fmt.Errorf("contract address is empty")
	}

	// 从文件加载上次存储的状态
	data, err := os.ReadFile(l.cachePath)
	if err == nil {
		var state map[string]uint64
		if err := json.Unmarshal(data, &state); err == nil {
			if height, ok := state["height"]; ok {
				l.logger.Info("Loaded cached height", map[string]any{
					"height": fmt.Sprintf("%v", height),
				})
				fromHeight = max(height, fromHeight) // 取相对较新块高
			}
		}
	}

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

	// 解析批次大小
	heightBatch := uint64(100)
	for {
		select {
		case <-l.ctx.Done():
			l.logger.Info("parseLoop stopped", map[string]any{
				"height": l.status.Height.Load(),
				"reason": l.ctx.Err(),
			})
			return

		case <-ticker.C:
			latestHeight := l.client.LatestHeight() - l.confirmBlocks
			fromHeight := l.status.Height.Load()

			// 解析所有待处理区块
			for fromHeight <= latestHeight {
				// 避免循环阻塞
				select {
				case <-l.ctx.Done():
					l.logger.Info("parseLoop stopped", map[string]any{
						"height": fmt.Sprintf("%v", fromHeight),
						"reason": l.ctx.Err(),
					})
					return
				default:
				}

				// 解析间隔时间
				time.Sleep(l.parseInterval)

				// 解析单个区块
				toHeight := min(fromHeight+heightBatch-1, latestHeight)
				msgs, err := l.parseBlock(fromHeight, toHeight)
				if err != nil {
					strerr := err.Error()

					l.logger.Error("Failed to parse block", map[string]any{
						"fromHeight": fmt.Sprintf("%v", fromHeight),
						"toHeight":   fmt.Sprintf("%v", toHeight),
						"error":      strerr,
					})

					// 错误忽略策略
					if l.isIgnoreError {
						l.logger.Info("Ignoring error and continuing", map[string]any{
							"fromHeight": fmt.Sprintf("%v", fromHeight),
							"toHeight":   fmt.Sprintf("%v", toHeight),
							"error":      strerr,
						})
						continue
					}

					// 发送错误并退出
					select {
					case l.errCh <- err:
						l.logger.Info("Sent error to error channel", map[string]any{
							"fromHeight": fmt.Sprintf("%v", fromHeight),
							"toHeight":   fmt.Sprintf("%v", toHeight),
							"error":      strerr,
						})
					default:
						l.logger.Info("Error channel full, error not sent", map[string]any{
							"fromHeight": fmt.Sprintf("%v", fromHeight),
							"toHeight":   fmt.Sprintf("%v", toHeight),
							"error":      strerr,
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
							"msgType":    fmt.Sprintf("%T", msg),
							"nonceType":  nonceType,
							"nonce":      nonce,
							"fromHeight": fmt.Sprintf("%v", fromHeight),
							"toHeight":   fmt.Sprintf("%v", toHeight),
						})
					case <-l.ctx.Done():
						return
					}
				}

				// 存储具有确定性的区块高度（上一批区块）
				state := map[string]uint64{"height": fromHeight}
				data, _ := json.Marshal(state)
				os.WriteFile(l.cachePath, data, 0o644) // 忽略错误
				l.logger.Trace("Cached height to file", map[string]any{
					"height": fmt.Sprintf("%v", fromHeight),
				})
				// 更新解析高度
				fromHeight = toHeight + 1
				l.status.Height.Store(fromHeight)
			}
		}
	}
}

// parseBlock 解析单个区块
func (l *EventListener) parseBlock(fromHeight, toHeight uint64) ([]relayer.Message, error) {
	l.logger.Info("Parsing block", map[string]any{
		"fromHeight": fmt.Sprintf("%v", fromHeight),
		"toHeight":   fmt.Sprintf("%v", toHeight),
	})

	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	msgs := []relayer.Message{}

	query := ethereum.FilterQuery{
		FromBlock: new(big.Int).SetUint64(fromHeight),
		ToBlock:   new(big.Int).SetUint64(toHeight),
		Addresses: []common.Address{common.HexToAddress(l.client.contract.Address)},
		Topics:    EventTopics,
	}

	// 获取区块日志，失败重试
	var rawLogs []types.Log
	var err error
	for i := range 3 {
		rawLogs, err = l.client.client.FilterLogs(ctx, query)
		if err == nil {
			break
		}

		// 记录重试日志
		l.logger.Warn("Retry filterLogs", map[string]any{
			"fromHeight": fmt.Sprintf("%v", fromHeight),
			"toHeight":   fmt.Sprintf("%v", toHeight),
			"retry":      i + 1,
			"error":      err.Error(),
		})

		time.Sleep(3 * time.Second) // 等待3秒后重试
	}
	if err != nil {
		return nil, fmt.Errorf("filter logs failed: %w", err)
	}

	if len(rawLogs) > 0 {
		l.logger.Info("Found events", map[string]any{
			"fromHeight": fmt.Sprintf("%v", fromHeight),
			"toHeight":   fmt.Sprintf("%v", toHeight),
			"count":      len(rawLogs),
		})
	}

	for _, rawLog := range rawLogs {
		msg, err := l.parseEvent(rawLog)
		if err != nil {
			l.logger.Error("", map[string]any{
				"txHash": rawLog.TxHash.Hex(),
				"error":  err.Error(),
			})
			return nil, fmt.Errorf("parse event failed: %w", err)
		}

		// 如果解析成功且消息不为空，添加到消息列表
		if msg != nil && !reflect.ValueOf(msg).IsNil() {
			msgs = append(msgs, msg)
		}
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
			"height":  fmt.Sprintf("%v", rawLog.BlockNumber),
			"txHash":  rawLog.TxHash.Hex(),
			"topic":   rawLog.Topics[0].Hex(),
		})
		return nil, fmt.Errorf("unexpected event topic %s", rawLog.Topics[0].Hex())
	}
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent
func (l *EventListener) parseAddBridgeTokenEvent(rawLog types.Log) (*relayer.AddBridgeTokenMsg, error) {
	l.logger.Debug("Parsing AddBridgeTokenEvent", map[string]any{
		"height": fmt.Sprintf("%v", rawLog.BlockNumber),
		"txHash": rawLog.TxHash.Hex(),
	})

	if rawLog.Topics[0] != AddBridgeTokenSignature {
		return nil, fmt.Errorf("unexpected event topic for AddBridgeTokenEvent")
	}

	if len(rawLog.Topics) < 2 {
		return nil, fmt.Errorf("invalid AddBridgeTokenEvent: not enough topics")
	}

	tokenContract := common.BytesToAddress(rawLog.Topics[1].Bytes()).Hex()
	event := l.client.contract.ABI.Events["AddBridgeTokenEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(rawLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack AddBridgeTokenEvent data: %w", err)
	}

	msg := &relayer.AddBridgeTokenMsg{
		Network:       l.client.network,
		TokenContract: tokenContract,
		BlockHeight:   rawLog.BlockNumber,
		Name:          values[0].(string),
		Symbol:        values[1].(string),
		Decimals:      values[2].(uint8),
		EventNonce:    values[3].(*big.Int).Uint64(),
	}
	if !msg.Verify() {
		return nil, fmt.Errorf("invalid AddBridgeTokenMsg data")
	}

	l.logger.Info("Parsed AddBridgeTokenEvent", map[string]any{
		"height":     rawLog.BlockNumber,
		"txHash":     rawLog.TxHash.Hex(),
		"token":      msg.TokenContract,
		"eventNonce": msg.EventNonce,
		"name":       msg.Name,
		"symbol":     msg.Symbol,
		"decimals":   msg.Decimals,
	})

	return msg, nil
}

// parseSendToMeEvent 解析 SendToMeEvent
func (l *EventListener) parseSendToMeEvent(rawLog types.Log) (*relayer.SendToMeMsg, error) {
	l.logger.Debug("Parsing SendToMeEvent", map[string]any{
		"height": fmt.Sprintf("%v", rawLog.BlockNumber),
		"txHash": rawLog.TxHash.Hex(),
	})

	if rawLog.Topics[0] != SendToMeSignature {
		return nil, fmt.Errorf("unexpected event topic %s for SendToMeEvent", rawLog.Topics[0].Hex())
	}

	if len(rawLog.Topics) < 4 {
		return nil, fmt.Errorf("invalid SendToMeEvent: not enough topics")
	}

	event := l.client.contract.ABI.Events["SendToMeEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(rawLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack SendToMeEvent data: %w", err)
	}

	tokenContract := common.BytesToAddress(rawLog.Topics[1].Bytes()).Hex()
	sender := common.BytesToAddress(rawLog.Topics[2].Bytes()).Hex()
	receiverAddr := common.BytesToAddress(rawLog.Topics[3].Bytes())
	amount := values[0].(*big.Int)
	eventNonce := values[1].(*big.Int)

	receiver, err := bech32.ConvertAndEncode("me", receiverAddr.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to convert receiver address %s to bech32: %w", receiverAddr.Hex(), err)
	}

	msg := &relayer.SendToMeMsg{
		Network:       l.client.network,
		TokenContract: tokenContract,
		BlockHeight:   rawLog.BlockNumber,
		Sender:        sender,
		Receiver:      receiver,
		Amount:        amount.String(),
		EventNonce:    eventNonce.Uint64(),
	}
	if !msg.Verify() {
		return nil, fmt.Errorf("invalid SendToMeMsg data")
	}

	l.logger.Info("Parsed SendToMeEvent", map[string]any{
		"height":     rawLog.BlockNumber,
		"txHash":     rawLog.TxHash.Hex(),
		"token":      msg.TokenContract,
		"eventNonce": msg.EventNonce,
		"sender":     msg.Sender,
		"receiver":   msg.Receiver,
		"amount":     msg.Amount,
	})

	return msg, nil
}

// parseRelayerSetUpdatedEvent 解析 RelayerSetUpdatedEvent
func (l *EventListener) parseRelayerSetUpdatedEvent(rawLog types.Log) (*relayer.RelayerSetUpdateClaimMsg, error) {
	l.logger.Debug("Parsing RelayerSetUpdatedEvent", map[string]any{
		"height": fmt.Sprintf("%v", rawLog.BlockNumber),
		"txHash": rawLog.TxHash.Hex(),
	})

	if rawLog.Topics[0] != RelayerSetUpdatedSignature {
		return nil, fmt.Errorf("unexpected event topic %s for RelayerSetUpdatedEvent", rawLog.Topics[0].Hex())
	}

	if len(rawLog.Topics) < 2 {
		return nil, fmt.Errorf("invalid RelayerSetUpdatedEvent: not enough topics")
	}

	relayerSetNonce := new(big.Int).SetBytes(rawLog.Topics[1].Bytes()).Uint64()
	event := l.client.contract.ABI.Events["RelayerSetUpdatedEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(rawLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack RelayerSetUpdatedEvent data: %w", err)
	}

	eventNonce := values[0].(*big.Int).Uint64()
	RawRelayers := values[1].([]common.Address)
	Rawpowers := values[2].([]*big.Int)

	relayers := make([]string, len(RawRelayers))
	powers := make([]uint64, len(Rawpowers))
	for i, addr := range RawRelayers {
		relayers[i] = addr.Hex()
		powers[i] = Rawpowers[i].Uint64()
	}

	msg := &relayer.RelayerSetUpdateClaimMsg{
		BaseMsg: relayer.BaseMessage{
			Network: l.client.network,
			Height:  rawLog.BlockNumber,
			TxHash:  rawLog.TxHash.Hex(),
		},
		Network:         l.client.network,
		EventNonce:      eventNonce,
		RelayerSetNonce: relayerSetNonce,
		Relayers:        relayers,
		Powers:          powers,
	}

	if !msg.Verify() {
		return nil, fmt.Errorf("invalid RelayerSetUpdateClaimMsg data")
	}

	l.logger.Info("Parsed RelayerSetUpdatedEvent", map[string]any{
		"height":          rawLog.BlockNumber,
		"txHash":          rawLog.TxHash.Hex(),
		"eventNonce":      msg.EventNonce,
		"relayerSetNonce": relayerSetNonce,
		"relayers":        relayers,
	})

	return msg, nil
}

// parseTransactionBatchExecutedEvent 解析 TransactionBatchExecutedEvent
func (l *EventListener) parseTransactionBatchExecutedEvent(rawLog types.Log) (*relayer.OutgoingBatchClaimMsg, error) {
	l.logger.Debug("Parsing TransactionBatchExecutedEvent", map[string]any{
		"height": fmt.Sprintf("%v", rawLog.BlockNumber),
		"txHash": rawLog.TxHash.Hex(),
	})

	if rawLog.Topics[0] != TransactionBatchExecutedSignature {
		return nil, fmt.Errorf("unexpected event topic %s for TransactionBatchExecutedEvent", rawLog.Topics[0].Hex())
	}

	if len(rawLog.Topics) < 3 {
		return nil, fmt.Errorf("invalid TransactionBatchExecutedEvent: not enough topics")
	}

	batchNonce := new(big.Int).SetBytes(rawLog.Topics[1].Bytes()).Uint64()
	tokenContract := common.BytesToAddress(rawLog.Topics[2].Bytes()).Hex()

	event := l.client.contract.ABI.Events["TransactionBatchExecutedEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(rawLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack TransactionBatchExecutedEvent data: %w", err)
	}

	eventNonce := values[0].(*big.Int).Uint64()

	msg := &relayer.OutgoingBatchClaimMsg{
		BaseMsg: relayer.BaseMessage{
			Network: l.client.network,
			Height:  rawLog.BlockNumber,
			TxHash:  rawLog.TxHash.Hex(),
		},
		Network:       l.client.network,
		BlockHeight:   rawLog.BlockNumber,
		TokenContract: tokenContract,
		EventNonce:    eventNonce,
		BatchNonce:    batchNonce,
	}

	if !msg.Verify() {
		return nil, fmt.Errorf("invalid OutgoingBatchClaimMsg data")
	}

	l.logger.Info("Parsed TransactionBatchExecutedEvent", map[string]any{
		"height":        rawLog.BlockNumber,
		"txHash":        rawLog.TxHash.Hex(),
		"tokenContract": tokenContract,
		"eventNonce":    eventNonce,
		"batchNonce":    batchNonce,
	})

	return msg, nil
}
