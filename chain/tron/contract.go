package tron

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

var (
	AddBridgeTokenTopic = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
	SendToMeEventTopic  = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,string,uint256,uint256)"))
)

// check 检查客户端基本信息
func (c *Client) check(account address.Address) error {
	balance, err := c.GetBalance(account)
	if err != nil {
		return err
	}
	if c.minBalance != nil && balance.Cmp(c.minBalance) < 0 {
		c.logger.Warn("Low TRX balance", map[string]any{
			"address":  account.Hex(),
			"required": c.minBalance.String(),
			"balance":  balance.String(),
		})
	}

	return nil
}

// GetInState 获取跨入状态信息
func (c *Client) GetInNonce() *big.Int {
	return nil
}

// GetPerOutState 获取跨出状态信息
func (c *Client) GetOutNonce() *big.Int {
	return nil
}

func (c *Client) SubscribeInMsgs(state *relay.State, errs chan<- error) (*relay.Queue, error) {
	queue := relay.NewQueue(state.EventNonce, 1024)

	err := c.parseLoop(int64(state.Height.Uint64()), queue.InChan(), errs)
	if err != nil {
		return nil, err
	}

	return queue, nil
}

// ProcessLoop 跟踪最新区块高度
func (c *Client) parseLoop(fromHeight int64, msgs chan<- relay.Message, errs chan<- error) error {
	c.logger.Debug("Starting to track block height")

	var height atomic.Int64
	height.Store(fromHeight)

	c.wg.Add(1)
	go func() {
		ticker := time.NewTicker(3 * time.Second) // 波场出块时间约3秒
		defer ticker.Stop()
		defer c.wg.Done()

		for {
			select {
			case <-c.ctx.Done():
				c.logger.Debug("Stopping block height tracking")
				return
			case <-ticker.C:
				h := height.Load()
				block, err := c.client.GetBlockByNum(h)
				if err != nil {
					c.logger.Debug("Failed to get block", map[string]any{
						"height": h,
						"error":  err,
					})
					continue
				}
				// 解析区块并推送消息
				for _, tx := range block.Transactions {
					for _, log := range tx.GetLogs() {
						msg, err := c.parseEvent(log)
						if err != nil {
							c.logger.Error("Failed to parse log", map[string]any{
								"block": getHeight(block),
								"error": err,
							})
							errs <- fmt.Errorf("failed to parse log: %w", err)
							continue
						}
						if msg != nil {
							msgs <- msg
						}
					}
				}
				height.Add(1)
			}
		}
	}()

	return nil
}

// parseEvent 解析日志消息
func (c *Client) parseEvent(txLog *core.TransactionInfo_Log) (relay.Message, error) {
	if !strings.EqualFold(common.BytesToAddress(txLog.Address).Hex(), c.contractAddress) {
		return nil, nil
	}

	if len(txLog.Topics) == 0 {
		return nil, nil
	}

	topic := common.BytesToHash(txLog.Topics[0])
	switch topic {
	case AddBridgeTokenTopic:
		return c.parseAddBridgeTokenEvent(txLog)
	case SendToMeEventTopic:
		return c.parseSendToMeEvent(txLog)
	}

	return nil, nil
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent 事件
func (c *Client) parseAddBridgeTokenEvent(txLog *core.TransactionInfo_Log) (relay.Message, error) {
	if len(txLog.Topics) < 2 {
		return nil, fmt.Errorf("invalid AddBridgeTokenEvent: not enough topics")
	}

	event := c.contractABI.Events["AddBridgeTokenEvent"]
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

	c.logger.Info("Received AddBridgeToken event", map[string]any{
		"token":    rawMsg.TokenContract,
		"name":     rawMsg.Name,
		"symbol":   rawMsg.Symbol,
		"decimals": rawMsg.Decimals,
		"nonce":    rawMsg.EventNonce.String(),
	})

	return rawMsg, nil
}

// parseSendToMeEvent 解析 SendToMeEvent 事件
func (c *Client) parseSendToMeEvent(txLog *core.TransactionInfo_Log) (relay.Message, error) {
	if len(txLog.Topics) < 4 {
		return nil, fmt.Errorf("invalid SendToMeEvent: not enough topics")
	}

	event := c.contractABI.Events["SendToMeEvent"]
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

	c.logger.Info("Received SendToMe event", map[string]any{
		"token":    rawMsg.TokenContract,
		"sender":   rawMsg.Sender,
		"receiver": rawMsg.Receiver,
		"amount":   rawMsg.Amount,
		"nonce":    rawMsg.EventNonce.String(),
	})

	return rawMsg, nil
}

// ProcessOutMsgs 处理跨出消息
func (c *Client) ProcessOutMsgs(msgs <-chan relay.Message, feeCalculator relay.FeeCalculator, signerI signer.Signer, errs chan<- error) error {
	tronSigner, ok := signerI.(signer.TronSigner)
	if !ok {
		return fmt.Errorf("Tron requires TronSigner, got %T", signerI)
	}

	c.check(tronSigner.TronAddress())

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()

		for {
			select {
			case msg, ok := <-msgs:
				if !ok {
					c.logger.Info("Message channel closed, stopping ProcessOutMsgs")
					return
				}

				if err := c.processOutMsg(msg, feeCalculator, tronSigner); err != nil {
					// TODO: 是否能够失败重试
					c.logger.Error("Failed to process out message", map[string]any{
						"msg":   msg,
						"error": err,
					})
					// 上报错误并退出协程
					select {
					case errs <- err:
					case <-c.ctx.Done():
						return
					}
					return
				}

			case <-c.ctx.Done():
				c.logger.Info("ProcessOutMsgs stopped by context cancellation")
				return
			}
		}
	}()

	return nil
}

func (c *Client) processOutMsg(msg relay.Message, feeCalculator relay.FeeCalculator, tronSigner signer.TronSigner) error {
	switch m := msg.(type) {
	case relay.BatchOutMsg:
		return c.processBatchOutMsg(m, tronSigner)
	default:
		return fmt.Errorf("unsupported message type: %T", msg)
	}
}

// processMessage 处理单个跨链消息
func (c *Client) processBatchOutMsg(msg relay.BatchOutMsg, tronSigner signer.TronSigner) error {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	c.logger.Debug("Processing batch message", map[string]any{
		"nonce": msg.CompositeNonce,
	})

	relays := make([]common.Address, len(msg.Relayers))
	for i, r := range msg.Relayers {
		relays[i] = common.HexToAddress(r)
	}

	recivers := make([]common.Address, len(msg.Recivers))
	for i, r := range msg.Recivers {
		recivers[i] = common.HexToAddress(r)
	}

	// 发送交易
	txId, err := c.TriggerContract(ctx,
		tronSigner,
		"SubmitBatch",
		relays,
		msg.Powers,
		msg.V,
		msg.R,
		msg.S,
		msg.Amounts,
		recivers,
		msg.Fees,
		msg.CompositeNonce,
		common.HexToAddress(msg.Token),
		new(big.Int).SetUint64(msg.BatchTimeout),
		common.HexToAddress(msg.FeeReceiver),
	)
	if err != nil {
		c.logger.Error("Failed to submit batch transaction", map[string]any{
			"error": err,
		})
		return fmt.Errorf("failed to submit batch transaction: %w", err)
	}

	c.logger.Info("SubmitBatch transaction sent", map[string]any{
		"hash": txId,
	})

	return nil
}
