package meta

import (
	"context"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"

	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// 本地状态缓存文件
var CachePath = filepath.Join(".relayer", "meta-cache.json")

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
	Nonce    atomic.Uint64
	Quorum   atomic.Pointer[big.Int]
	relayers []string // 严格有序的中继器地址列表
	Powers   sync.Map
}

// NewEventListener 创建新的 Meta 事件监听器
func NewEventListener(client *Client, confirmBlocks uint64, parseInterval uint64, isIgnoreError bool) *EventListener {
	logger := log.WithComponent(fmt.Sprintf("meta-listener(%s)", client.Name()))

	// 创建缓存文件
	dir := filepath.Dir(CachePath)
	os.MkdirAll(dir, 0o755)
	if _, err := os.Stat(CachePath); os.IsNotExist(err) {
		os.WriteFile(CachePath, []byte{}, 0o644)
		logger.Info("Created cache file", map[string]any{
			"path": CachePath,
		})
	}

	return &EventListener{
		client:        client,
		confirmBlocks: confirmBlocks,
		parseInterval: time.Duration(parseInterval) * time.Millisecond,
		isIgnoreError: isIgnoreError,
		cachePath:     CachePath,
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
func (l *EventListener) Subscribe(remoteRelayerNonce uint64, msgChan chan<- relayer.Message) error {
	// 初始化 relay 缓存
	err := l.updateRelayerCache(remoteRelayerNonce)
	if err != nil {
		return fmt.Errorf("failed to update relayer cache: %w", err)
	}
	l.logger.Info("Initialized relayer cache", map[string]any{
		"relayerNonce": l.currentRelayer.Nonce.Load(),
	})

	// TODO: 忽略块高延迟
	go l.relaySetConfirmLoop(msgChan)
	go l.relaySetUpdateLoop(msgChan)
	go l.outgoingBatchLoop(msgChan)
	go l.BatchConfirmLoop(msgChan)

	return nil
}

// relaySetUpdateLoop 监听 RelaySetUpdate 事件
func (l *EventListener) relaySetUpdateLoop(msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(BlockTime * 2)
	defer ticker.Stop()

	for {
		select {
		case <-l.ctx.Done():
			l.logger.Info("ParseRelaySetUpdateLoop stopped")
			return
		case <-ticker.C:
			msg, err := l.parseRelaySetUpdateMsg()
			if err != nil {
				l.logger.Error("Failed to parse RelaySetUpdateMsg", map[string]any{
					"error": err.Error(),
				})
			}
			if msg != nil {
				l.logger.Info("Message sent", map[string]any{
					"msgType":      fmt.Sprintf("%T", msg),
					"relayerNonce": msg.NewRelayerNonce,
				})
				msgChan <- msg
			}
		}
	}
}

// parseRelaySetUpdateMsg 解析 RelaySetUpdate 事件
func (l *EventListener) parseRelaySetUpdateMsg() (*relayer.RelaySetUpdateMsg, error) {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	msg := &relayer.RelaySetUpdateMsg{}
	network := l.client.bridgeInfo.RemoteNetwork
	currentRelayerNonce := l.currentRelayer.Nonce.Load()

	// 获取最新中继器集合信息
	newResp, err := l.client.gravity.CurrentRelayerSet(ctx, &gravitypes.QueryCurrentRelayerSetRequest{
		ChainName: network,
	})
	if err != nil {
		l.logger.Error("Failed to get current relayer set", map[string]any{
			"network": network,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to get current relayer set: %w", err)
	}

	// 判断是否需要更新中继器集合
	if newResp.RelayerSet.Nonce <= currentRelayerNonce {
		return nil, nil
	}

	// 更新本地中继器缓存
	err = l.updateRelayerCache(newResp.RelayerSet.Nonce)
	if err != nil {
		l.logger.Error("Failed to update relayer cache", map[string]any{
			"network": network,
			"nonce":   newResp.RelayerSet.Nonce,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to update relayer cache: %w", err)
	}

	// 插入NewRelayer集合信息
	msg.NewRelayerNonce = newResp.RelayerSet.Nonce
	for _, member := range newResp.RelayerSet.Members {
		msg.NewRelayers = append(msg.NewRelayers, member.ExternalAddress)
		msg.NewPowers = append(msg.NewPowers, member.Power)
	}

	// 获取CurrentRelayer对NewRelayer的确认签名信息
	confirmResp, err := l.client.gravity.RelayerSetConfirmsByNonce(ctx, &gravitypes.QueryRelayerSetConfirmsByNonceRequest{
		ChainName: network,
		Nonce:     msg.NewRelayerNonce,
	})
	if err != nil {
		l.logger.Error("Failed to get relayer set confirms", map[string]any{
			"network": network,
			"nonce":   msg.NewRelayerNonce,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to get relayer set confirms: %w", err)
	}

	// 插入CurrentRelayer集合信息
	msg.CurrentRelayerNonce = currentRelayerNonce

	// 严格按照中继器顺序获取确认信息（CurrentRelayer对NewRelayer的签名信息）
	confirmPowerSum := big.NewInt(0)
	for _, relayer := range l.currentRelayer.relayers {
		// 获取中继器基本信息
		powerAny, ok := l.currentRelayer.Powers.Load(relayer)
		if !ok {
			l.logger.Error("Can not get relayer power in relayer cache", map[string]any{
				"network":     network,
				"relayrNonce": msg.NewRelayerNonce,
				"relayer":     relayer,
			})
			return nil, fmt.Errorf("can not get relayer power in relayer cache")
		}
		power := powerAny.(uint64)
		msg.CurrentRelayers = append(msg.CurrentRelayers, relayer)
		msg.CurrentPowers = append(msg.CurrentPowers, power)

		// 获取中继器确认信息
		var confirm *gravitypes.MsgRelayerSetConfirm
		for _, cfm := range confirmResp.Confirms {
			if cfm.ExternalAddress == relayer {
				confirm = cfm
				break
			}
		}

		// 解析中继器签名信息（未签名留空）
		v := byte(0)
		r := [32]byte{}
		s := [32]byte{}
		if confirm != nil {
			v, r, s = common.SignatureToVRS(confirm.Signature)
			confirmPowerSum.Add(confirmPowerSum, new(big.Int).SetUint64(power))
		}
		msg.Vs = append(msg.Vs, v)
		msg.Rs = append(msg.Rs, r)
		msg.Ss = append(msg.Ss, s)
	}

	// 判断确认权重阈值，权重不足则忽略该事件
	if confirmPowerSum.Cmp(l.currentRelayer.Quorum.Load()) < 0 {
		l.logger.Info("Ignore RelayerSetUpdate, not enough power confirmations ", map[string]any{
			"network":      network,
			"relayerNonce": msg.NewRelayerNonce,
			"confirmPower": confirmPowerSum.String(),
			"threshold":    l.currentRelayer.Quorum.Load().String(),
		})
		return nil, nil
	}

	if !msg.Verify() {
		return msg, fmt.Errorf("invalid RelayerSetUpdateMsg data")
	}

	l.logger.Info("Parsed RelayerSetUpdateMsg", map[string]any{
		"network":      network,
		"relayerNonce": msg.NewRelayerNonce,
	})

	// 更新缓存
	l.updateRelayerCache(newResp.RelayerSet.Nonce)

	return msg, nil
}

func (l *EventListener) relaySetConfirmLoop(msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(BlockTime * 2)
	defer ticker.Stop()

	for {
		select {
		case <-l.ctx.Done():
			l.logger.Info("ParseRelaySetConfirmLoop stopped")
			return
		case <-ticker.C:
			msgs, err := l.parseRelaySetConfirmMsg()
			if err != nil {
				l.logger.Error("Failed to parse RelaySetConfirmMsg", map[string]any{
					"error": err.Error(),
				})
			}
			if len(msgs) == 0 {
				continue
			}
			for _, msg := range msgs {
				l.logger.Info("Message sent", map[string]any{
					"msgType":      fmt.Sprintf("%T", msg),
					"relayerNonce": msg.RelayerNonce,
				})
				msgChan <- msg
			}
		}
	}
}

func (l *EventListener) parseRelaySetConfirmMsg() ([]*relayer.RelaySetConfirmMsg, error) {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	msgs := []*relayer.RelaySetConfirmMsg{}
	network := l.client.bridgeInfo.RemoteNetwork

	// 获取待确认的中继器信息（每次仅处理一页）
	resp, err := l.client.gravity.LastPendingRelayerSetRequestByAddr(ctx, &gravitypes.QueryLastPendingRelayerSetRequestByAddrRequest{
		ChainName:      network,
		RelayerAddress: l.client.bridgeInfo.RelayerAddress,
	})
	if err != nil {
		l.logger.Error("Failed to get pending relayer set", map[string]any{
			"network": network,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to get pending relayer set: %w", err)
	}

	// 没有待确认的中继器集合
	if len(resp.RelayerSets) == 0 {
		return nil, nil
	}

	// 解析待确认的中继器集合
	for _, relayerSet := range resp.RelayerSets {
		msg := &relayer.RelaySetConfirmMsg{
			Network:      network,
			RelayerNonce: relayerSet.Nonce,
			Len:          uint64(len(relayerSet.Members)),
		}
		if !msg.Verify() {
			l.logger.Error("Invalid RelaySetConfirmMsg data", map[string]any{
				"relayerNonce": msg.RelayerNonce,
				"len":          msg.Len,
			})
			continue
		}

		l.logger.Info("Parsed RelaySetConfirmMsg", map[string]any{
			"relayerNonce": msg.RelayerNonce,
			"len":          msg.Len,
		})
		msgs = append(msgs, msg)
	}

	return msgs, nil
}

func (l *EventListener) BatchConfirmLoop(msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(BlockTime)
	defer ticker.Stop()

	for {
		select {
		case <-l.ctx.Done():
			l.logger.Info("ParseBatchConfirmLoop stopped")
			return
		case <-ticker.C:
			msg, err := l.parseBatchConfirmMsg()
			if err != nil {
				l.logger.Error("Failed to parse BatchConfirmMsg", map[string]any{
					"error": err.Error(),
				})
			}
			if msg != nil {
				l.logger.Info("Message sent", map[string]any{
					"msgType":      fmt.Sprintf("%T", msg),
					"relayerNonce": msg.BatchNonce,
				})
				msgChan <- msg
			}
		}
	}
}

func (l *EventListener) parseBatchConfirmMsg() (*relayer.BatchConfirmMsg, error) {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	network := l.client.bridgeInfo.RemoteNetwork

	resp, err := l.client.gravity.LastPendingBatchRequestByAddr(ctx, &gravitypes.QueryLastPendingBatchRequestByAddrRequest{
		ChainName:      network,
		RelayerAddress: l.client.bridgeInfo.RelayerAddress,
	})
	if err != nil {
		l.logger.Error("Failed to get last pending batch", map[string]any{
			"network": network,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to get last pending batch: %w", err)
	}

	// 没有待确认的批次
	if resp.Batch == nil {
		return nil, nil
	}

	l.logger.Info("Parsed BatchConfirmMsg", map[string]any{
		"batchNonce": resp.Batch.BatchNonce,
	})

	return &relayer.BatchConfirmMsg{
		Network:       network,
		TokenContract: resp.Batch.TokenContract,
		BatchNonce:    resp.Batch.BatchNonce,
	}, nil
}

func (l *EventListener) outgoingBatchLoop(msgChan chan<- relayer.Message) {
	ticker := time.NewTicker(BlockTime)
	defer ticker.Stop()

	for {
		select {
		case <-l.ctx.Done():
			l.logger.Info("ParseOutgoingBatchLoop stopped")
			return
		case <-ticker.C:
			msgs, err := l.parseOutgoingBatchMsg()
			if err != nil {
				l.logger.Error("Failed to parse OutgoingBatchMsg", map[string]any{
					"error": err.Error(),
				})
			}
			if len(msgs) == 0 {
				continue
			}
			for _, msg := range msgs {

				l.logger.Info("Message sent", map[string]any{
					"msgType":      fmt.Sprintf("%T", msg),
					"relayerNonce": msg.CompositeNonce[0],
					"batchNonce":   msg.CompositeNonce[1],
				})
				msgChan <- msg
			}
		}
	}
}

func (l *EventListener) parseOutgoingBatchMsg() ([]*relayer.OutgoingBatchMsg, error) {
	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	msgs := []*relayer.OutgoingBatchMsg{}
	network := l.client.bridgeInfo.RemoteNetwork

	// 获取最新的待处理批次（每次仅处理一页）
	resp, err := l.client.gravity.OutgoingTxBatches(ctx, &gravitypes.QueryOutgoingTxBatchesRequest{
		ChainName: network,
	})
	if err != nil {
		l.logger.Error("failed to get outgoing batch", map[string]any{
			"network": network,
			"error":   err.Error(),
		})
		return nil, fmt.Errorf("failed to get outgoing batch: %w", err)
	}

	// 没有待确认的批次集合
	if len(resp.Batches) == 0 {
		return nil, nil
	}

	for _, batch := range resp.Batches {
		msg := &relayer.OutgoingBatchMsg{}

		// 获取batch交易信息
		batchResp, err := l.client.gravity.BatchRequestByNonce(ctx, &gravitypes.QueryBatchRequestByNonceRequest{
			ChainName:     network,
			TokenContract: batch.TokenContract,
			Nonce:         batch.BatchNonce,
		})
		if err != nil {
			l.logger.Error("Failed to get batch info", map[string]any{
				"network":       network,
				"tokenContract": batch.TokenContract,
				"nonce":         batch.BatchNonce,
				"error":         err.Error(),
			})
			return nil, fmt.Errorf("failed to get batch info: %w", err)
		}

		// 设置batch交易信息
		msg.TokenContract = batch.TokenContract
		msg.BatchTimeout = batchResp.Batch.BatchTimeout
		msg.CompositeNonce = [2]uint64{l.currentRelayer.Nonce.Load(), batch.BatchNonce}
		for _, tx := range batchResp.Batch.Transactions {
			msg.Receivers = append(msg.Receivers, tx.DestAddress)
			msg.Amounts = append(msg.Amounts, tx.Token.Amount.String())
			msg.Fees = append(msg.Fees, tx.Fee.Amount.String())
		}

		// 获取batch确认信息
		confirmResp, err := l.client.gravity.BatchConfirms(ctx, &gravitypes.QueryBatchConfirmsRequest{
			ChainName:     network,
			TokenContract: batch.TokenContract,
			Nonce:         batch.BatchNonce,
		})
		if err != nil {
			l.logger.Error("Failed to get batch confirms", map[string]any{
				"network":       network,
				"tokenContract": batch.TokenContract,
				"nonce":         batch.BatchNonce,
				"error":         err.Error(),
			})
			return nil, fmt.Errorf("failed to get batch confirms: %w", err)
		}

		// 严格按照中继器顺序获取确认信息（CurrentRelayer对NewRelayer的签名信息）
		confirmPowerSum := big.NewInt(0)
		for _, relayer := range l.currentRelayer.relayers {
			// 获取中继器基本信息
			powerAny, ok := l.currentRelayer.Powers.Load(relayer)
			if !ok {
				l.logger.Error("Can not get relayer power in relayer cache", map[string]any{
					"network":     network,
					"relayrNonce": msg.CompositeNonce[0],
					"relayer":     relayer,
				})
				return nil, fmt.Errorf("can not get relayer power in relayer cache")
			}
			power := powerAny.(uint64)
			msg.Relayers = append(msg.Relayers, relayer)
			msg.Powers = append(msg.Powers, power)

			// 获取中继器确认信息
			var confirm *gravitypes.MsgConfirmBatch
			for _, cfm := range confirmResp.Confirms {
				if cfm.ExternalAddress == relayer {
					confirm = cfm
					break
				}
			}

			// 解析中继器签名信息（未签名留空）
			v := byte(0)
			r := [32]byte{}
			s := [32]byte{}
			if confirm != nil {
				v, r, s = common.SignatureToVRS(confirm.Signature)
				confirmPowerSum.Add(confirmPowerSum, new(big.Int).SetUint64(power))
			}
			msg.Vs = append(msg.Vs, v)
			msg.Rs = append(msg.Rs, r)
			msg.Ss = append(msg.Ss, s)
		}

		// 判断确认权重阈值，权重不足则忽略该事件
		quorum := l.currentRelayer.Quorum.Load()
		if quorum != nil && confirmPowerSum.Cmp(quorum) < 0 {
			l.logger.Info("Ignore OutgoingBatchMsg, not enough power confirmations", map[string]any{
				"network":       network,
				"tokenContract": batch.TokenContract,
				"batchNonce":    batch.BatchNonce,
				"confirmPower":  confirmPowerSum.String(),
				"threshold":     quorum.String(),
			})
			return nil, nil
		}

		if !msg.Verify() {
			return nil, fmt.Errorf("invalid OutgoingBatchMsg data")
		}

		l.logger.Info("Parsed OutgoingBatchMsg", map[string]any{
			"network":       network,
			"tokenContract": batch.TokenContract,
			"batchNonce":    batch.BatchNonce,
			"relayerCount":  len(msg.Relayers),
		})

		msgs = append(msgs, msg)
	}

	return msgs, nil
}

// updateRelayerCache 更新当前验证人缓存
func (l *EventListener) updateRelayerCache(nonce uint64) error {
	l.logger.Debug("Updating relayer cache", map[string]any{
		"nonce": nonce,
	})

	ctx, cancel := context.WithTimeout(l.ctx, l.client.timeout)
	defer cancel()

	network := l.client.bridgeInfo.RemoteNetwork
	resp, err := l.client.gravity.RelayerSetRequest(ctx, &gravitypes.QueryRelayerSetRequestRequest{
		ChainName: network,
		Nonce:     nonce,
	})
	if err != nil {
		l.logger.Error("Failed to get relayer set request", map[string]any{
			"network": network,
			"error":   err.Error(),
		})
		return fmt.Errorf("failed to get relayer set request: %w", err)
	}

	powerSum := big.NewInt(0)
	for _, member := range resp.RelayerSet.Members {
		l.currentRelayer.relayers = append(l.currentRelayer.relayers, member.ExternalAddress)
		l.currentRelayer.Powers.Store(member.ExternalAddress, member.Power)
		powerSum.Add(powerSum, new(big.Int).SetUint64(member.Power))
	}

	quorum, err := common.CalculateQuorum(powerSum)
	if err != nil {
		return fmt.Errorf("failed to calculate relayer power quorum: %w", err)
	}
	l.currentRelayer.Quorum.Store(quorum)
	l.currentRelayer.Nonce.Store(resp.RelayerSet.Nonce)

	checkpoint, err := resp.RelayerSet.GetCheckpoint(l.client.bridgeInfo.GravityId)
	if err != nil {
		return fmt.Errorf("failed to get relayer set checkpoint: %w", err)
	}
	l.logger.Debug("Relayer cache updated", map[string]any{
		"network":    network,
		"nonce":      resp.RelayerSet.Nonce,
		"checkpoint": fmt.Sprintf("0x%x", checkpoint),
		"quorum":     quorum,
	})

	return nil
}
