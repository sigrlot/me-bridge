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

var InMsgSignature = crypto.Keccak256Hash([]byte("SendToMeEvent(address,address,bytes32,bytes32,uint256,uint256)"))

// BSC 跨入事件订阅主题
var InMsgTopic = [][]common.Hash{
	{InMsgSignature},
}

// GetInState 获取跨入状态信息
func (c *Client) GetInState() (*big.Int, *big.Int) {
	return big.NewInt(0), big.NewInt(int64(c.latestHeight))
}

// GetPerOutState 获取预跨出状态信息
// Deprecated: 跨入端不需要实现此方法
func (c *Client) GetPerOutState() (*big.Int, *big.Int) {
	panic("no need to implement")
}

// GetBatchOutState 获取批量跨出状态信息
func (c *Client) GetBatchOutState() (*big.Int, *big.Int) {
	return big.NewInt(0), big.NewInt(0)
}

// GetInMsg 将链上日志解析为 InMsg
func (c *Client) GetInMsg(log types.Log) (relay.InMsg, error) {
	// 校验事件签名
	// TODO: 删除错误返回
	if log.Topics[0] != InMsgSignature {
		return relay.InMsg{}, errors.New("unexpected event topic for SendToMeEvent")
	}

	sender := common.BytesToAddress(log.Topics[2].Bytes()).Hex()
	receiver := log.Topics[3].Hex() //

	amount := new(big.Int).SetBytes(log.Data[32:64])
	nonce := new(big.Int).SetBytes(log.Data[64:96])

	m := relay.InMsg{
		Nonce:    nonce,
		TxHash:   log.TxHash.Hex(),
		Sender:   sender,
		Receiver: receiver,
		Amount:   amount.String(),
	}
	return m, nil
}

// FilterInMsgs 根据高度范围获取历史跨入消息（使用 abigen 迭代器）
func (c *Client) FilterInMsgs(fromHeight, toHeight *big.Int) ([]relay.InMsg, error) {
	inMsgs := []relay.InMsg{}

	// TODO: 增加区块范围限制
	query := ethereum.FilterQuery{
		FromBlock: fromHeight,
		ToBlock:   toHeight,
		Addresses: []common.Address{common.HexToAddress(c.address)},
		Topics:    InMsgTopic,
	}

	rawLogs, err := c.Client.FilterLogs(context.Background(), query)
	if err != nil {
		return nil, err
	}

	for _, rawLog := range rawLogs {
		m, err := c.GetInMsg(rawLog)
		if err != nil {
			return nil, err
		}
		inMsgs = append(inMsgs, m)
	}

	return inMsgs, nil
}

// SubscribeToInMsgs 订阅跨入事件（使用 abigen 订阅）
func (c *Client) SubscribeToInMsgs(msgs chan relay.InMsg, errs chan error) error {
	query := ethereum.FilterQuery{
		Addresses: []common.Address{common.HexToAddress(c.address)},
		Topics:    InMsgTopic,
	}

	rawLogs := make(chan types.Log)
	sub, err := c.WsClient.SubscribeFilterLogs(context.Background(), query, rawLogs)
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
				inMsgs, err := c.GetInMsg(rawLog)
				if err != nil {
					c.logger.Error("Failed to parse relay log", map[string]any{
						"log":   rawLog,
						"error": err,
					})
					continue
				}
				msgs <- inMsgs
			}
		}
	}()

	return nil
}

// ProcessInMsgs 处理跨链消息
func (c *Client) ProcessBatchOutMsgs(msgs <-chan relay.BatchOutMsg, errs chan error, feeCalculator relay.FeeCalculator, ethSigner signer.ETHSigner) error {
	go func() {
		for {
			select {
			case msg := <-msgs:
				if err := c.processBatchOutMsg(msg, ethSigner); err != nil {
					// TODO: 是否能够失败重试
					c.logger.Error("Failed to process batch out message", map[string]any{
						"msg":   msg,
						"error": err,
					})
					// 上报错误并退出协程
					errs <- err
					return
				}
			}
		}
	}()

	return nil
}

// processMessage 处理单个跨链消息
func (c *Client) processBatchOutMsg(msg relay.BatchOutMsg, ethSigner signer.ETHSigner) error {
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

	// TODO: 自己维护 nonce
	nonce, err := c.GetNonce(ethSigner.EthAddress().Hex())
	if err != nil {
		return fmt.Errorf("failed to fetch nonce: %w", err)
	}

	// TODO: 增加默认GASPrice
	gasPrice, err := c.Client.SuggestGasPrice(ctx)
	if err != nil {
		return fmt.Errorf("failed to fetch gas price: %w", err)
	}

	opts := &bind.TransactOpts{
		From:     ethSigner.EthAddress(),
		Nonce:    new(big.Int).SetUint64(nonce),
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

	c.nonce.Add(1)
	c.logger.Info("SubmitBatch transaction sent", map[string]any{
		"hash":      tx.Hash().Hex(),
		"nonce":     nonce,
		"gas_price": gasPrice.String(),
	})

	return nil
}
