package bsc

import (
	"context"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

var (
	SendToMeEventSignature  = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,bytes32,bytes32,uint256,uint256)"))
	AddBridgeTokenSignature = crypto.Keccak256Hash([]byte("AddBridgeTokenEvent(address,string,string,uint8,uint256)"))
)

// BSC 跨入事件订阅主题
var EventTopics = [][]common.Hash{
	{SendToMeEventSignature, AddBridgeTokenSignature},
}

// GetInState 获取跨入状态信息
func (c *Client) GetInNonce() *big.Int {
	return nil
}

// GetOutState 获取跨出状态信息
func (c *Client) GetOutNonce() *big.Int {
	return nil
}

func (c *Client) SubscribeInMsgs(state *relay.State, errs chan<- error) (*relay.Queue, error) {
	queue := relay.NewQueue(state.EventNonce, 1024)

	// 订阅跨入消息
	if err := c.subscribeInMsgs(queue.InChan(), errs); err != nil {
		return nil, err
	}

	// 获取历史跨入消息（在已经创建订阅后,避免出现区块间隔）
	curHeight, err := c.GetLatestHeight()
	if err != nil {
		return nil, err
	}
	err = c.filterInMsgs(state.Height, curHeight, queue.InChan())
	if err != nil {
		return nil, err
	}

	return queue, nil
}

// filterInMsgs 根据高度范围获取历史跨入消息（使用 abigen 迭代器）
func (c *Client) filterInMsgs(fromHeight, toHeight *big.Int, msgs chan<- relay.Message) error {
	query := ethereum.FilterQuery{
		FromBlock: fromHeight,
		ToBlock:   toHeight,
		Addresses: []common.Address{common.HexToAddress(c.address)},
		Topics:    EventTopics,
	}

	rawLogs, err := c.Client.FilterLogs(context.Background(), query)
	if err != nil {
		return err
	}

	for _, rawLog := range rawLogs {
		msg, err := c.parseEvent(rawLog)
		if err != nil {
			return err
		}
		msgs <- msg
	}

	return nil
}

// SubscribeMsgs 订阅跨入事件
func (c *Client) subscribeInMsgs(msgs chan<- relay.Message, errs chan<- error) error {
	query := ethereum.FilterQuery{
		Addresses: []common.Address{common.HexToAddress(c.address)},
		Topics:    EventTopics,
	}

	rawLogs := make(chan types.Log)
	sub, err := c.WsClient.SubscribeFilterLogs(c.ctx, query, rawLogs)
	if err != nil {
		c.logger.Error("Failed to subscribe to relay logs", map[string]any{
			"address": c.address,
			"wsurl":   c.wsURI,
			"error":   err,
		})
		return err
	}

	go func() {
		defer sub.Unsubscribe()
		for {
			select {
			case err := <-sub.Err():
				c.logger.Error("Relay log subscription error", map[string]any{
					"address": c.address,
					"wsurl":   c.wsURI,
					"error":   err,
				})
				// 上报错误并退出协程
				errs <- err
				return
			case rawLog := <-rawLogs:
				msg, err := c.parseEvent(rawLog)
				if err != nil {
					c.logger.Error("Failed to parse relay log", map[string]any{
						"log":   rawLog,
						"error": err,
					})
					continue
				}
				// 只处理 SendInMsg 类型的消息
				if sendMsg, ok := msg.(relay.SendInMsg); ok {
					msgs <- sendMsg
				}
			}
		}
	}()

	return nil
}

// GetInMsg 将链上日志解析为 InMsg
func (c *Client) parseEvent(log types.Log) (relay.Message, error) {
	// 校验事件签名
	switch log.Topics[0] {
	case SendToMeEventSignature:
		return c.parseSendToMeEvent(log)
	case AddBridgeTokenSignature:
		return c.parseAddBridgeTokenEvent(log)
	default:
		c.logger.Error("Unexpected event topic", map[string]any{
			"address": log.Address.Hex(),
			"block":   log.BlockNumber,
			"txHash":  log.TxHash.Hex(),
			"topic":   log.Topics[0].Hex(),
		})
		return nil, fmt.Errorf("unexpected event topic %s", log.Topics[0].Hex())
	}
}

// parseSendToMeEvent 解析 SendToMeEvent
func (c *Client) parseSendToMeEvent(log types.Log) (relay.SendInMsg, error) {
	if log.Topics[0] != SendToMeEventSignature {
		return relay.SendInMsg{}, fmt.Errorf("unexpected event topic %s for SendToMeEvent", log.Topics[0].Hex())
	}
	event := c.contractABI.Events["SendToMeEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(log.Data)
	if err != nil {
		return relay.SendInMsg{}, fmt.Errorf("failed to unpack SendToMeEvent data: %w", err)
	}

	tokenContract := common.BytesToAddress(log.Topics[1].Bytes()).Hex()
	sender := common.BytesToAddress(log.Topics[1].Bytes()).Hex()
	receiver := common.BytesToAddress(log.Topics[2].Bytes()).Hex()
	amount := values[4].(*big.Int)
	nonce := values[5].(*big.Int)

	return relay.SendInMsg{
		TokenContract: tokenContract,
		Sender:        sender,
		Receiver:      receiver,
		Amount:        amount.String(),
		EventNonce:    nonce,
	}, nil
}

// parseAddBridgeTokenEvent 解析 AddBridgeTokenEvent
func (c *Client) parseAddBridgeTokenEvent(log types.Log) (relay.AddTokenMsg, error) {
	if log.Topics[0] != AddBridgeTokenSignature {
		return relay.AddTokenMsg{}, errors.New("unexpected event topic for AddBridgeTokenEvent")
	}

	if len(log.Topics) < 2 {
		return relay.AddTokenMsg{}, errors.New("invalid AddBridgeTokenEvent: not enough topics")
	}

	tokenContract := common.BytesToAddress(log.Topics[1].Bytes()).Hex()
	event := c.contractABI.Events["AddBridgeTokenEvent"]
	values, err := event.Inputs.NonIndexed().Unpack(log.Data)
	if err != nil {
		return relay.AddTokenMsg{}, fmt.Errorf("failed to unpack AddBridgeTokenEvent data: %w", err)
	}

	return relay.AddTokenMsg{
		TokenContract: tokenContract,
		Name:          values[0].(string),
		Symbol:        values[1].(string),
		Decimals:      values[2].(uint8),
		EventNonce:    values[3].(*big.Int),
	}, nil
}

// ProcessInMsgs 处理跨链消息
func (c *Client) ProcessOutMsgs(msgs <-chan relay.Message, feeCalculator relay.FeeCalculator, signerI signer.Signer, errs chan<- error) error {
	// TODO: 改为泛型
	ethSigner, ok := signerI.(signer.ETHSigner)
	if !ok {
		return fmt.Errorf("BSC requires EthSigner, got %T", signerI)
	}

	nonce, err := c.GetNonce(ethSigner.EthAddress().Hex())
	if err != nil {
		return fmt.Errorf("failed to fetch nonce: %w", err)
	}
	c.nonce.Store(nonce)

	go func() {
		for {
			select {
			case msg := <-msgs:
				if err := c.processOutMsg(msg, feeCalculator, ethSigner); err != nil {
					// TODO: 是否能够失败重试
					c.logger.Error("Failed to process batch out message", map[string]any{
						"msg":   msg,
						"error": err,
					})
					// 上报错误并退出协程
					errs <- err
					return
				}
			case <-c.stopCh:
				return
			}
		}
	}()

	return nil
}

func (c *Client) processOutMsg(msg relay.Message, feeCalculator relay.FeeCalculator, ethSigner signer.ETHSigner) error {
	switch m := msg.(type) {
	case relay.BatchOutMsg:
		return c.processBatchOutMsg(m, feeCalculator, ethSigner)
	default:
		return fmt.Errorf("unsupported message type: %T", msg)
	}
}

// processMessage 处理单个跨链消息
func (c *Client) processBatchOutMsg(msg relay.BatchOutMsg, feeCalculator relay.FeeCalculator, ethSigner signer.ETHSigner) error {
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

	// TODO: 增加默认GasPrice
	gasPrice, err := c.Client.SuggestGasPrice(ctx)
	if err != nil {
		return fmt.Errorf("failed to fetch gas price: %w", err)
	}

	// TODO: 增加GAS估算和限制
	opts := &bind.TransactOpts{
		From:     ethSigner.EthAddress(),
		Nonce:    new(big.Int).SetUint64(c.nonce.Load()),
		Value:    big.NewInt(0),
		GasPrice: gasPrice,
		Context:  ctx,
		Signer: func(address common.Address, tx *types.Transaction) (*types.Transaction, error) {
			signedTx, err := ethSigner.SignEthTx(ctx, tx, c.chainID)
			if err != nil {
				return nil, fmt.Errorf("failed to sign transaction: %w", err)
			}

			return signedTx, nil
		},
	}

	// TODO: 计算手续费
	tx, err := c.contract.SubmitBatch(
		opts,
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
		"hash":      tx.Hash().Hex(),
		"nonce":     c.nonce,
		"gas_price": gasPrice.String(),
	})

	c.nonce.Add(1)
	return nil
}

// 关闭客户端连接
func (c *Client) Stop() {
	// 取消订阅
	c.cancel()
	// 退出process协程
	close(c.stopCh)

	if c.Client != nil {
		c.Client.Close()
	}
	if c.WsClient != nil {
		c.WsClient.Close()
	}
}
