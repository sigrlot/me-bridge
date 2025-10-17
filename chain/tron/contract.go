package tron

import (
	"context"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/signer"
)

// GetInState 获取跨入状态信息
func (c *Client) GetInState() (*big.Int, *big.Int) {
	// TODO: 实现实际的跨入序列号逻辑
	return big.NewInt(0), big.NewInt(int64(c.height))
}

// GetPerOutState 获取预跨出状态信息（跨入端不需要实现）
func (c *Client) GetPerOutState() (*big.Int, *big.Int) {
	// 跨入端不需要实现
	return big.NewInt(0), big.NewInt(0)
}

// GetBatchOutState 获取批量跨出状态信息
func (c *Client) GetBatchOutState() (*big.Int, *big.Int) {
	// TODO: 实现实际的批量跨出序列号逻辑
	return big.NewInt(0), big.NewInt(0)
}

// ProcessInMsgs 处理跨链消息
func (c *Client) ProcessBatchOutMsgs(msgs <-chan relay.BatchOutMsg, errs chan error, feeCalculator relay.FeeCalculator, tronSigner signer.TronSigner) error {
	go func() {
		for {
			select {
			case msg := <-msgs:
				if err := c.processBatchOutMsg(msg, tronSigner); err != nil {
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
	txId, err := c.SendTransaction(ctx,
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
