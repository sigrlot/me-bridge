package tron

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/cosmos/cosmos-sdk/types/bech32"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/api"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	"github.com/st-chain/me-bridge/utils"
	"github.com/st-chain/me-bridge/utils/address"
)

// Event topic signatures
var (
	AddBridgeTokenSignature           = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
	SendToMeSignature                 = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,bytes32,uint256,uint256)"))
	RelayerSetUpdatedSignature        = crypto.Keccak256Hash([]byte("RelayerSetUpdatedEvent(uint256,uint256,address[],uint256[])"))
	TransactionBatchExecutedSignature = crypto.Keccak256Hash([]byte("TransactionBatchExecutedEvent(uint256,address,uint256)"))
)

// EventListener 实现 relayer.Listener 接口，监听 Tron 链上的跨链事件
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

// NewEventListener 创建新的 Tron 事件监听器
func NewEventListener(client *Client, confirmBlocks uint64, parseInterval uint64, isIgnoreError bool) *EventListener {
	logger := log.WithComponent(fmt.Sprintf("tron-listener(%s)", client.Name()))

	// 创建缓存文件
	// homeDir, _ := os.UserHomeDir()
	cachePath := filepath.Join(".relayer", "tron-cache.json")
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
}

// Init 初始化监听器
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
	l.logger.Debug("Tron EventListener closing")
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
	// 从文件加载上次存储的状态
	data, err := os.ReadFile(l.cachePath)
	if err == nil {
		var state map[string]uint64
		if err := json.Unmarshal(data, &state); err == nil {
			if height, ok := state["height"]; ok {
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
				"height": l.status.Height.Load(),
				"reason": l.ctx.Err(),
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
					l.logger.Info("parseLoop stopped", map[string]any{
						"height": l.status.Height.Load(),
						"reason": l.ctx.Err(),
					})
					return
				default:
				}

				// 解析间隔时间
				time.Sleep(l.parseInterval)

				// 解析单个区块
				msgs, err := l.parseBlock(int64(parseHeight))
				if err != nil {
					strerr := err.Error()

					l.logger.Error("Failed to parse block", map[string]any{
						"height": fmt.Sprintf("%v", parseHeight),
						"error":  strerr,
					})

					// 错误忽略策略
					if l.isIgnoreError {
						l.logger.Info("Ignoring error and continuing", map[string]any{
							"height": fmt.Sprintf("%v", parseHeight),
							"error":  strerr,
						})
						continue
					}
					// 发送错误并退出
					select {
					case l.errCh <- err:
						l.logger.Info("Sent error to error channel", map[string]any{
							"height": fmt.Sprintf("%v", parseHeight),
							"error":  strerr,
						})
					default:
						l.logger.Warn("Error channel is full, dropping error", map[string]any{
							"height": fmt.Sprintf("%v", parseHeight),
							"error":  strerr,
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
							"height":    fmt.Sprintf("%v", parseHeight),
						})
					case <-l.ctx.Done():
						return
					}
				}

				// 更新解析高度
				parseHeight++
				l.status.Height.Store(parseHeight)
				// 存储区块高度
				state := map[string]uint64{"height": parseHeight}
				data, _ := json.Marshal(state)
				os.WriteFile(l.cachePath, data, 0o644) // 忽略错误
			}
		}
	}
}

// parseBlock 解析单个区块
func (l *EventListener) parseBlock(height int64) ([]relayer.Message, error) {
	l.logger.Info("Parsing block", map[string]any{
		"height": fmt.Sprintf("%v", height),
	})

	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	msgs := []relayer.Message{}

	// 获取区块，失败时重试
	var block *api.BlockExtention
	var err error
	for i := range 3 {
		block, err = l.client.client.GetBlockByNum2(ctx, &api.NumberMessage{Num: height})
		if err == nil {
			break
		}

		// 记录重试日志
		l.logger.Warn("Retry get block", map[string]any{
			"height": fmt.Sprintf("%v", height),
			"retry":  i + 1,
			"error":  err.Error(),
		})

		time.Sleep(3 * time.Second) // 等待3秒后重试
	}
	if err != nil {
		return nil, fmt.Errorf("get block failed: %w", err)
	}

	blockHeight := uint64(height)

	// 解析区块中的所有交易
	for _, tx := range block.Transactions {

		// 获取交易，失败重试
		var txInfo *core.TransactionInfo
		var err error
		for i := range 3 {
			txInfo, err = l.client.client.GetTransactionInfoById(ctx, &api.BytesMessage{Value: tx.GetTxid()})
			if err == nil {
				break
			}

			l.logger.Warn("Failed to get transaction info, retrying", map[string]any{
				"height": fmt.Sprintf("%v", height),
				"txid":   fmt.Sprintf("%x", tx.GetTxid()),
				"retry":  i + 1,
				"error":  err.Error(),
			})

			time.Sleep(3 * time.Second) // 等待3秒后重试
		}

		// 解析交易日志
		for _, txLog := range txInfo.Log {
			msg, err := l.parseEvent(txLog, blockHeight, tx)
			if err != nil {
				l.logger.Error("Failed to parse log", map[string]any{
					"height": height,
					"txid":   fmt.Sprintf("%x", tx.GetTxid()),
					"error":  err.Error(),
				})
				return nil, fmt.Errorf("parse event failed: %w", err)
			}

			// 如果解析成功且消息不为空，添加到消息列表
			if msg != nil && !reflect.ValueOf(msg).IsNil() {
				msgs = append(msgs, msg)
			}
		}
	}

	if len(msgs) > 0 {
		l.logger.Info("Found events", map[string]any{
			"height": fmt.Sprintf("%v", height),
			"count":  len(msgs),
		})
	}

	return msgs, nil
}

// parseEvent 解析事件日志为消息（带区块高度）
func (l *EventListener) parseEvent(txLog *core.TransactionInfo_Log, blockHeight uint64, tx *api.TransactionExtention) (relayer.Message, error) {
	// 检查合约地址
	if !strings.EqualFold(address.BytesToTronBase58(txLog.Address), l.client.contract.Address) {
		return nil, nil
	}

	// 检查 topic
	if len(txLog.Topics) == 0 {
		return nil, nil
	}

	// 解析 topic
	topic := common.BytesToHash(txLog.Topics[0])
	switch topic {
	case AddBridgeTokenSignature:
		return l.parseAddBridgeTokenEvent(txLog, blockHeight, tx)
	case SendToMeSignature:
		return l.parseSendToMeEvent(txLog, blockHeight, tx)
	case RelayerSetUpdatedSignature:
		return l.parseRelayerSetUpdatedEvent(txLog, blockHeight, tx)
	case TransactionBatchExecutedSignature:
		return l.parseTransactionBatchExecutedEvent(txLog, blockHeight, tx)
	default:
		return nil, nil // 不是目标事件，忽略

	}
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent 事件
func (l *EventListener) parseAddBridgeTokenEvent(txLog *core.TransactionInfo_Log, height uint64, tx *api.TransactionExtention) (*relayer.AddBridgeTokenMsg, error) {
	if len(txLog.Topics) < 2 {
		return nil, fmt.Errorf("invalid AddBridgeTokenEvent: not enough topics")
	}

	// 解析事件
	event := l.client.contract.ABI.Events["AddBridgeTokenEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack AddBridgeTokenEvent data: %w", err)
	}

	tokenContract := address.BytesToTronBase58(txLog.Topics[1][12:])
	name := values[0].(string)
	symbol := values[1].(string)
	decimals := values[2].(uint8)
	eventNonce := values[3].(*big.Int).Uint64()

	// 构造消息
	msg := &relayer.AddBridgeTokenMsg{
		Network:       l.client.network,
		TokenContract: tokenContract,
		BlockHeight:   height,
		Name:          name,
		Symbol:        symbol,
		Decimals:      decimals,
		EventNonce:    eventNonce,
	}
	if !msg.Verify() {
		return nil, fmt.Errorf("invalid AddBridgeTokenMsg data")
	}

	// 记录日志
	l.logger.Info("Parsed AddBridgeTokenEvent", map[string]any{
		"height":        height,
		"txHash":        fmt.Sprintf("%x", tx.GetTxid()),
		"eventNonce":    eventNonce,
		"tokenContract": tokenContract,
		"symbol":        symbol,
		"decimals":      decimals,
	})

	return msg, nil
}

// parseSendToMeEvent 解析 SendToMeEvent 事件
func (l *EventListener) parseSendToMeEvent(txLog *core.TransactionInfo_Log, height uint64, tx *api.TransactionExtention) (*relayer.SendToMeMsg, error) {
	if len(txLog.Topics) < 4 {
		return nil, fmt.Errorf("invalid SendToMeEvent: not enough topics")
	}

	// 解析事件
	event := l.client.contract.ABI.Events["SendToMeEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack SendToMeEvent data: %w", err)
	}

	tokenContract := address.BytesToTronBase58(txLog.Topics[1][12:])
	sender := address.BytesToTronBase58(txLog.Topics[2][12:])
	receiverAddr := common.BytesToAddress(txLog.Topics[3]) // 会自动处理[12:]
	receiver, err := bech32.ConvertAndEncode("me", receiverAddr.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to convert receiver address %s to bech32: %w", receiverAddr.Hex(), err)
	}
	amount := values[0].(*big.Int).String()
	eventNonce := values[1].(*big.Int).Uint64()

	// 构造消息
	msg := &relayer.SendToMeMsg{
		Network:       l.client.network,
		TokenContract: tokenContract,
		BlockHeight:   height,
		Sender:        sender,
		Receiver:      receiver,
		Amount:        amount,
		EventNonce:    eventNonce,
	}
	if !msg.Verify() {
		return nil, fmt.Errorf("invalid SendToMeMsg data")
	}

	// 记录日志
	l.logger.Info("Parsed SendToMeEvent", map[string]any{
		"height":        height,
		"txHash":        fmt.Sprintf("%x", tx.GetTxid()),
		"eventNonce":    eventNonce,
		"tokenContract": tokenContract,
		"sender":        sender,
		"receiver":      receiver,
		"amount":        amount,
	})

	return msg, nil
}

// parseRelayerSetUpdatedEvent 解析 RelayerSetUpdatedEvent 事件
func (l *EventListener) parseRelayerSetUpdatedEvent(txLog *core.TransactionInfo_Log, height uint64, tx *api.TransactionExtention) (*relayer.RelayerSetUpdateClaimMsg, error) {
	if len(txLog.Topics) < 2 {
		return nil, fmt.Errorf("invalid RelayerSetUpdatedEvent: not enough topics")
	}

	// 解析事件
	relayerSetNonce := new(big.Int).SetBytes(txLog.Topics[1]).Uint64()

	event := l.client.contract.ABI.Events["RelayerSetUpdatedEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack RelayerSetUpdatedEvent data: %w", err)
	}

	eventNonce := values[0].(*big.Int).Uint64()
	relayersRaw := values[1].([]common.Address)
	powersRaw := values[2].([]*big.Int)

	members := make([]string, len(relayersRaw))
	for i, addr := range relayersRaw {
		members[i] = address.BytesToTronBase58(addr.Bytes())
	}

	// 构造消息
	msg := &relayer.RelayerSetUpdateClaimMsg{
		BaseMsg: relayer.BaseMessage{
			Network: l.client.network,
			Height:  height,
			TxHash:  fmt.Sprintf("%x", tx.GetTxid()),
		},
		Network:         l.client.network,
		EventNonce:      eventNonce,
		RelayerSetNonce: relayerSetNonce,
		Relayers:        members,
		Powers:          utils.SliceBigIntToUint64(powersRaw),
	}
	if !msg.Verify() {
		return nil, fmt.Errorf("invalid RelayerSetUpdateClaimMsg data")
	}

	// 记录日志
	l.logger.Info("Parsed RelayerSetUpdatedEvent", map[string]any{
		"height":          height,
		"txHash":          fmt.Sprintf("%x", tx.GetTxid()),
		"eventNonce":      eventNonce,
		"relayerSetNonce": relayerSetNonce,
	})

	return msg, nil
}

// parseTransactionBatchExecutedEvent 解析 TransactionBatchExecutedEvent 事件
func (l *EventListener) parseTransactionBatchExecutedEvent(txLog *core.TransactionInfo_Log, height uint64, tx *api.TransactionExtention) (*relayer.OutgoingBatchClaimMsg, error) {
	if len(txLog.Topics) < 3 {
		return nil, fmt.Errorf("invalid TransactionBatchExecutedEvent: not enough topics")
	}

	// 解析事件
	batchNonce := new(big.Int).SetBytes(txLog.Topics[1]).Uint64()
	tokenContract := address.BytesToTronBase58(txLog.Topics[2][12:])

	event := l.client.contract.ABI.Events["TransactionBatchExecutedEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(txLog.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack TransactionBatchExecutedEvent data: %w", err)
	}

	eventNonce := values[0].(*big.Int).Uint64()

	// 构造消息
	msg := &relayer.OutgoingBatchClaimMsg{
		BaseMsg: relayer.BaseMessage{
			Network: l.client.network,
			Height:  height,
			TxHash:  fmt.Sprintf("%x", tx.GetTxid()),
		},
		Network:       l.client.network,
		BlockHeight:   height,
		TokenContract: tokenContract,
		EventNonce:    eventNonce,
		BatchNonce:    batchNonce,
	}
	if !msg.Verify() {
		return nil, fmt.Errorf("invalid OutgoingBatchClaimMsg data")
	}

	// 记录日志
	l.logger.Info("Parsed TransactionBatchExecutedEvent", map[string]any{
		"height":        height,
		"txHash":        fmt.Sprintf("%x", tx.GetTxid()),
		"eventNonce":    eventNonce,
		"batchNonce":    batchNonce,
		"tokenContract": tokenContract,
	})

	return msg, nil
}
