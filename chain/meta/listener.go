package meta

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	rpctypes "github.com/cometbft/cometbft/rpc/core/types"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	"github.com/st-chain/me-bridge/utils"

	abcitypes "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// var EventQuery = "message.action='/metaearth.gravity.MsgSendToExternal' or message.action='/metaearth.gravity.MsgRequestBatch'"
var EventQuery = "bonded_relayer or relayer_set_update" + " or " + "outgoing_batch"

// EventListener 实现 relayer.Listener 接口，监听 Meta 链上的跨链事件
type EventListener struct {
	client        *Client
	confirmBlocks uint64        // 确认区块数
	parseInterval time.Duration // 区块解析间隔（毫秒）
	isIgnoreError bool          // 是否忽略事件解析过程中出现的错误，"true:忽略并继续运行", "false:失败并触发错误恢复机制"
	status        *relayer.ListenerStatus
	cachePath     string // 块高缓存文件路径

	currentRelayer RelayerInfo
	errCh          chan error
	logger         *log.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

type RelayerInfo struct {
	Nonce  atomic.Uint64
	Quorum atomic.Pointer[big.Int]
	Powers sync.Map
}

// NewEventListener 创建新的 Meta 事件监听器
func NewEventListener(client *Client, confirmBlocks uint64, parseInterval uint64, isIgnoreError bool) *EventListener {
	logger := log.WithComponent(fmt.Sprintf("meta-listener(%s)", client.Name()))

	// 创建缓存文件
	// homeDir, _ := os.UserHomeDir()
	cachePath := filepath.Join(".relayer", "meta-cache.json")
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

	// 初始化 relay 缓存
	err := l.updateRelayerCache()
	if err != nil {
		return fmt.Errorf("failed to update relayer cache: %w", err)
	}

	return nil
}

// Close 关闭监听器
func (l *EventListener) Close() error {
	l.logger.Debug("Meta EventListener closing")
	if l.cancel != nil {
		l.cancel()
	}
	l.wg.Wait()

	l.logger.Info("Meta EventListener closed")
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

	l.logger.Info("Meta EventListener started", map[string]any{
		"fromHeight": fmt.Sprintf("%v", fromHeight),
	})

	return nil
}

// parseLoop 解析区块并提取跨链事件
func (l *EventListener) parseLoop(msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(5 * time.Second) // Meta 链出块时间约 5-6 秒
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
						"height": fmt.Sprintf("%v", parseHeight),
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

					// 错误策略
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

				// 存储区块高度
				state := map[string]uint64{"height": parseHeight}
				data, _ := json.Marshal(state)
				os.WriteFile(l.cachePath, data, 0o644) // 忽略错误
				l.logger.Trace("Cached height to file", map[string]any{
					"height": fmt.Sprintf("%v", parseHeight),
				})
				// 更新解析高度
				parseHeight++
				l.status.Height.Store(parseHeight)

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

	// 获取区块，失败重试
	var block *rpctypes.ResultBlock
	var err error
	for i := range 3 {
		block, err = l.client.rpcClient.Block(ctx, &height)
		if err == nil && block.Block != nil {
			break
		}

		// 记录重试日志
		l.logger.Warn("Retry fetch block", map[string]any{
			"height": fmt.Sprintf("%v", height),
			"retry":  i + 1,
			"error":  err.Error(),
		})

		time.Sleep(3 * time.Second) // 等待3秒后重试
	}
	if err != nil {
		return nil, fmt.Errorf("fetch block failed: %w", err)
	}

	// 解析区块中的所有交易
	for _, tx := range block.Block.Data.Txs {

		// 查询交易，失败重试
		var txResult *rpctypes.ResultTx
		var err error
		for i := range 3 {
			txResult, err = l.client.rpcClient.Tx(ctx, tx.Hash(), true)
			if err == nil {
				break
			}

			// 记录重试日志
			l.logger.Warn("Failed to fetch transaction, retrying...", map[string]any{
				"height": fmt.Sprintf("%v", height),
				"txHash": fmt.Sprintf("%X", tx.Hash()),
				"retry":  i + 1,
				"error":  err.Error(),
			})

			time.Sleep(3 * time.Second) // 等待3秒后重试
		}

		// 解析交易中的事件
		for _, event := range txResult.TxResult.Events {
			msg, err := l.parseEvent(ctx, event, height, hex.EncodeToString(tx.Hash()))
			if err != nil {
				l.logger.Error("Failed to parse event", map[string]any{
					"height": fmt.Sprintf("%v", height),
					"type":   event.Type,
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

// parseEvent 解析事件并返回 relayer.Message
func (l *EventListener) parseEvent(ctx context.Context, event abcitypes.Event, height int64, txHash string) (msg relayer.Message, err error) {
	switch event.Type {
	case gravitypes.EventTypeRelayerSetUpdate:
		// relay更新事件
		return l.parseRelayerSetUpdateEvent(ctx, event, height, txHash)
	case gravitypes.EventTypeRelayerSetConfirm:
		// relay更新确认事件
		return l.parseRelayerSetConfirmEvent(ctx, event, height, txHash)
	case gravitypes.EventTypeOutgoingBatch:
		// 批量转账事件
		return l.parseOutgoingBatchEvent(ctx, event, height, txHash)
	case gravitypes.EventTypeOutgoingBatchConfirm:
		// 批量转账确认事件
		return l.parseOutgoingBatchConfirmEvent(ctx, event, height, txHash)
	}

	return msg, nil
}

// parseRelayerSetUpdateEvent 解析relay集合更新事件
func (l *EventListener) parseRelayerSetUpdateEvent(ctx context.Context, event abcitypes.Event, height int64, txHash string) (*relayer.RelaySetConfirmMsg, error) {
	msg := &relayer.RelaySetConfirmMsg{}

	// 解析事件
	for _, attr := range event.Attributes {
		switch attr.Key {
		case sdk.AttributeKeyModule:
			msg.Network = attr.Value
		case gravitypes.AttributeKeyRelayerSetNonce:
			msg.RelayerNonce = utils.StringToUint64(attr.Value)
		case gravitypes.AttributeKeyRelayerSetLen:
			msg.Len = utils.StringToUint64(attr.Value)
		}
	}
	if !msg.Verify() {
		return nil, fmt.Errorf("invalid RelaySetConfirmMsg data")
	}

	// 注意：触发更新 relayer 缓存
	if err := l.updateRelayerCache(); err != nil {
		return msg, fmt.Errorf("failed to update relayer cache: %w", err)
	}

	// 记录日志
	l.logger.Info("Parsed RelayerSetUpdateEvent", map[string]any{
		"height":       height,
		"txHash":       txHash,
		"network":      msg.Network,
		"relayerNonce": msg.RelayerNonce,
		"len":          msg.Len,
	})

	return msg, nil
}

// parseRelayerSetConfirmEvent 解析relay集合确认事件
func (l *EventListener) parseRelayerSetConfirmEvent(ctx context.Context, event abcitypes.Event, height int64, txHash string) (*relayer.RelaySetUpdateMsg, error) {
	ctx, cancel := context.WithTimeout(ctx, l.client.timeout)
	defer cancel()

	msg := &relayer.RelaySetUpdateMsg{}
	rawEvent := &relayer.RelaySetConfirmEvent{}

	// 解析事件
	for _, attr := range event.Attributes {
		switch attr.Key {
		case sdk.AttributeKeyModule:
			rawEvent.Network = attr.Value
		case sdk.AttributeKeySender:
			rawEvent.Sender = attr.Value
		}
	}
	msg.RawEvent = rawEvent

	// 获取NewRelayer信息
	msg.NewRelayerNonce = l.currentRelayer.Nonce.Load()
	newResp, err := l.client.gravity.RelayerSetConfirmsByNonce(ctx, &gravitypes.QueryRelayerSetConfirmsByNonceRequest{
		ChainName: msg.RawEvent.Network,
		Nonce:     msg.NewRelayerNonce,
	})
	if err != nil {
		l.logger.Error("Failed to get relayer set confirm by nonce", map[string]any{
			"network": msg.RawEvent.Network,
			"nonce":   msg.NewRelayerNonce,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to get relayer set confirm by nonce: %w", err)
	}

	// 解析签名信息
	ConfirmPowerSum := big.NewInt(0)
	for _, confirm := range newResp.Confirms {

		// 确定验证人是否在当前验证人集合中
		// 可用前提：中继器没有完成与它相关的所有交易的中继工作前，不会也不能被替换，所以中继器总是能从当前中继器记录中获取到权重信息
		// TODO: 如果中继器在BFT容错范围内没有工作，是否会导致它在追块处理的时候，获取不到权重信息而无法恢复工作？
		powerAny, ok := l.currentRelayer.Powers.Load(confirm.ExternalAddress)
		if !ok {
			l.logger.Error("Can't get relayer power in relayer set confirm", map[string]any{
				"network":     msg.RawEvent.Network,
				"relayrNonce": msg.NewRelayerNonce,
				"relayer":     confirm.ExternalAddress,
			})

			// 验证人不在当前验证人集合中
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
		v, r, s := utils.SignatureToVRS(confirm.Signature)
		msg.Vs = append(msg.Vs, v)
		msg.Rs = append(msg.Rs, r)
		msg.Ss = append(msg.Ss, s)
	}

	// 判断确认权重阈值，权重不足则忽略该事件
	// TODO: 目前验证人不全的情况下，合约checkpoint逻辑过不了？
	if ConfirmPowerSum.Cmp(l.currentRelayer.Quorum.Load()) < 0 {
		l.logger.Info("Ignore RelayerSetConfirmEvent, not enough power confirmations ", map[string]any{
			"network":      msg.RawEvent.Network,
			"relayerNonce": msg.NewRelayerNonce,
			"confirmPower": ConfirmPowerSum.String(),
			"threshold":    l.currentRelayer.Quorum.Load().String(),
		})
		return nil, nil
	}

	// 获取CurrentRelayer集合信息
	msg.CurrentRelayerNonce = msg.NewRelayerNonce - 1
	currentResp, err := l.client.gravity.RelayerSetConfirmsByNonce(ctx, &gravitypes.QueryRelayerSetConfirmsByNonceRequest{
		ChainName: msg.RawEvent.Network,
		Nonce:     msg.CurrentRelayerNonce,
	})
	if err != nil {
		l.logger.Error("failed to get relayer set confirm by nonce", map[string]any{
			"network": msg.RawEvent.Network,
			"nonce":   msg.CurrentRelayerNonce,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to get relayer set confirm by nonce: %w", err)
	}

	// 从缓存中获取 power 信息
	for _, confirm := range currentResp.Confirms {
		msg.CurrentRelayers = append(msg.CurrentRelayers, confirm.ExternalAddress)

		// 从缓存的 Powers map 中获取 power
		powerAny, ok := l.currentRelayer.Powers.Load(confirm.ExternalAddress)
		if ok {
			power := powerAny.(uint64)
			msg.CurrentPowers = append(msg.CurrentPowers, power)
		} else {
			// 如果缓存中没有，使用 0（可能需要刷新缓存）
			l.logger.Warn("Power not found in cache for relayer", map[string]any{
				"relayer": confirm.ExternalAddress,
			})
			msg.CurrentPowers = append(msg.CurrentPowers, 0)
		}
	}

	if !msg.Verify() {
		return msg, fmt.Errorf("invalid RelayerSetConfirmMsg data")
	}

	l.logger.Info("Parsed RelayerSetConfirmEvent", map[string]any{
		"height":       height,
		"txHash":       txHash,
		"network":      msg.RawEvent.Network,
		"relayerNonce": msg.NewRelayerNonce,
		"len":          len(msg.NewRelayers),
	})

	return msg, nil
}

// parseRelayerSetConfirmEvent 解析批量转账事件
func (l *EventListener) parseOutgoingBatchEvent(ctx context.Context, event abcitypes.Event, height int64, txHash string) (*relayer.BatchConfirmMsg, error) {
	msg := &relayer.BatchConfirmMsg{}
	for _, attr := range event.Attributes {
		switch attr.Key {
		case sdk.AttributeKeyModule:
			msg.Network = attr.Value
		case gravitypes.AttributeKeyTokenContract:
			msg.TokenContract = attr.Value
		case gravitypes.AttributeKeyOutgoingBatchNonce:
			msg.BatchNonce = utils.StringToUint64(attr.Value)
		case gravitypes.AttributeKeyOutgoingTxIds:
			msg.TxIds = attr.Value
		case gravitypes.AttributeKeyOutgoingBatchTimeout:
			msg.BatchTimeout = utils.StringToUint64(attr.Value)
		}
	}

	if !msg.Verify() {
		return nil, fmt.Errorf("invalid OutgoingBatchConfirmMsg data")
	}

	l.logger.Info("Parsed OutgoingBatchEvent", map[string]any{
		"height":       height,
		"txHash":       txHash,
		"batchNonce":   msg.BatchNonce,
		"txIds":        msg.TxIds,
		"batchTimeout": msg.BatchTimeout,
	})

	return msg, nil
}

// parseOutgoingBatchConfirmEvent 解析批量转账确认事件
func (l *EventListener) parseOutgoingBatchConfirmEvent(ctx context.Context, event abcitypes.Event, height int64, txHash string) (*relayer.OutgoingBatchMsg, error) {
	ctx, cancel := context.WithTimeout(ctx, l.client.timeout)
	defer cancel()

	msg := &relayer.OutgoingBatchMsg{}
	rawEvent := &relayer.OutgoingBatchConfirmEvent{}

	// 解析事件
	for _, attr := range event.Attributes {
		switch attr.Key {
		case sdk.AttributeKeyModule:
			rawEvent.Network = attr.Value
		case gravitypes.AttributeKeyTokenContract:
			rawEvent.TokenContract = attr.Value
		case gravitypes.AttributeKeyOutgoingBatchNonce:
			rawEvent.BatchNonce = utils.StringToUint64(attr.Value)
		case sdk.AttributeKeySender:
			rawEvent.Sender = attr.Value
		}
	}
	msg.RawEvent = rawEvent

	// 获取batch交易信息
	batchResp, err := l.client.gravity.BatchRequestByNonce(ctx, &gravitypes.QueryBatchRequestByNonceRequest{
		ChainName:     rawEvent.Network,
		TokenContract: rawEvent.TokenContract,
		Nonce:         rawEvent.BatchNonce,
	})
	if err != nil {
		l.logger.Error("failed to get batch info", map[string]any{
			"network":       rawEvent.Network,
			"tokenContract": rawEvent.TokenContract,
			"nonce":         rawEvent.BatchNonce,
			"error":         err.Error(),
		})
		return nil, fmt.Errorf("failed to get batch info: %w", err)
	}

	// 设置batch交易信息
	msg.BatchTimeout = batchResp.Batch.BatchTimeout

	for _, tx := range batchResp.Batch.Transactions {
		msg.Receivers = append(msg.Receivers, tx.DestAddress)
		msg.Amounts = append(msg.Amounts, tx.Token.Amount.String())
		msg.Fees = append(msg.Fees, tx.Fee.Amount.String())
	}

	// 获取relay集合信息
	relaysResp, err := l.client.gravity.CurrentRelayerSet(ctx, &gravitypes.QueryCurrentRelayerSetRequest{
		ChainName: rawEvent.Network,
	})
	if err != nil {
		l.logger.Error("failed to get relayer set request", map[string]any{
			"network": rawEvent.Network,
			"nonce":   rawEvent.BatchNonce,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to get relayer set request: %w", err)
	}

	// 解析relay集合权重
	relayPowers := make(map[string]uint64)
	for _, member := range relaysResp.RelayerSet.Members {
		relayPowers[member.ExternalAddress] = member.Power
	}

	// 获取batch确认信息
	confirmResp, err := l.client.gravity.BatchConfirms(ctx, &gravitypes.QueryBatchConfirmsRequest{
		ChainName:     rawEvent.Network,
		TokenContract: rawEvent.TokenContract,
		Nonce:         rawEvent.BatchNonce,
	})
	if err != nil {
		l.logger.Error("failed to get batch confirms", map[string]any{
			"network":       rawEvent.Network,
			"tokenContract": rawEvent.TokenContract,
			"nonce":         rawEvent.BatchNonce,
			"error":         err.Error(),
		})
		return nil, fmt.Errorf("failed to get batch confirms: %w", err)
	}

	// 解析relay确认信息
	confirmPowerSum := big.NewInt(0)
	for _, confirm := range confirmResp.Confirms {
		power := relayPowers[confirm.ExternalAddress]
		if power == 0 {
			l.logger.Error("can not get relayer power in batch confirm", map[string]any{
				"network":       rawEvent.Network,
				"tokenContract": rawEvent.TokenContract,
				"batchNonce":    rawEvent.BatchNonce,

				"relayNonce": rawEvent.BatchNonce,
				"relayer":    confirm.ExternalAddress,
			})
			continue
		}

		confirmPowerSum.Add(confirmPowerSum, new(big.Int).SetUint64(power))
		msg.Relayers = append(msg.Relayers, confirm.ExternalAddress)
		msg.Powers = append(msg.Powers, power)

		v, r, s := utils.SignatureToVRS(confirm.Signature)
		msg.Vs = append(msg.Vs, v)
		msg.Rs = append(msg.Rs, r)
		msg.Ss = append(msg.Ss, s)
	}

	// 判断确认权重阈值
	quorum := l.currentRelayer.Quorum.Load()
	if quorum != nil && confirmPowerSum.Cmp(quorum) < 0 {
		l.logger.Info("Ignore OutgoingBatchConfirmEvent, not enough power confirmations", map[string]any{
			"network":       rawEvent.Network,
			"tokenContract": rawEvent.TokenContract,
			"batchNonce":    rawEvent.BatchNonce,
			"confirmPower":  confirmPowerSum.String(),
			"threshold":     quorum.String(),
		})
		return nil, nil
	}

	msg.CompositeNonce = [2]uint64{l.currentRelayer.Nonce.Load(), rawEvent.BatchNonce}

	if !msg.Verify() {
		return msg, fmt.Errorf("invalid OutgoingBatchMsg data")
	}

	l.logger.Info("Parsed OutgoingBatchConfirmEvent", map[string]any{
		"height":        height,
		"txHash":        txHash,
		"network":       rawEvent.Network,
		"tokenContract": rawEvent.TokenContract,
		"batchNonce":    rawEvent.BatchNonce,
		"relayerCount":  len(msg.Relayers),
	})

	return msg, nil
}

// updateRelayerCache 更新当前验证人缓存
func (l *EventListener) updateRelayerCache() error {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	network := l.client.bridgeInfo.RemoteNetwork
	resp, err := l.client.gravity.CurrentRelayerSet(ctx, &gravitypes.QueryCurrentRelayerSetRequest{
		ChainName: network,
	})
	if err != nil {
		l.logger.Error("failed to get relayer set request", map[string]any{
			"network": network,
			"error":   err.Error(),
		})
		return fmt.Errorf("failed to get relayer set request: %w", err)
	}

	powerSum := big.NewInt(0)
	for _, member := range resp.RelayerSet.Members {
		l.currentRelayer.Powers.Store(member.ExternalAddress, member.Power)
		powerSum.Add(powerSum, new(big.Int).SetUint64(member.Power))
	}

	quorum, err := utils.CalculateQuorum(powerSum)
	if err != nil {
		return fmt.Errorf("failed to calculate relayer power quorum: %w", err)
	}
	l.currentRelayer.Quorum.Store(quorum)
	l.currentRelayer.Nonce.Store(resp.RelayerSet.Nonce)

	l.logger.Info("cache relayer nonce and quorum", map[string]any{
		"network": network,
		"nonce":   resp.RelayerSet.Nonce,
		"quorum":  quorum,
	})

	return nil
}
