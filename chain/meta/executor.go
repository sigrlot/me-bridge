package meta

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"sync/atomic"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/st-chain/me-bridge/chain"
	briderr "github.com/st-chain/me-bridge/errors"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	sign "github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/types"
	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// gasLimits 定义了不同交易类型的默认 Gas 限制
var gasLimits = map[string]uint64{
	"/metaearth.gravity.v1.MsgRelayerSetConfirm":     500000,
	"/metaearth.gravity.v1.MsgRelayerSetUpdateClaim": 500000,
	"/metaearth.gravity.v1.MsgBridgeTokenClaim":      500000,
	"/metaearth.gravity.v1.MsgSendToMeClaim":         500000,
	"/metaearth.gravity.v1.MsgRequestBatch":          500000,
	"/metaearth.gravity.v1.MsgConfirmBatch":          500000,
	"/metaearth.gravity.v1.MsgSendToExternalClaim":   500000,
}

var fees = map[string]cosmostypes.Coins{
	"/metaearth.gravity.v1.MsgRelayerSetConfirm":     cosmostypes.NewCoins(cosmostypes.NewInt64Coin("umec", 50000)),
	"/metaearth.gravity.v1.MsgRelayerSetUpdateClaim": cosmostypes.NewCoins(cosmostypes.NewInt64Coin("umec", 50000)),
	"/metaearth.gravity.v1.MsgBridgeTokenClaim":      cosmostypes.NewCoins(cosmostypes.NewInt64Coin("umec", 50000)),
	"/metaearth.gravity.v1.MsgSendToMeClaim":         cosmostypes.NewCoins(cosmostypes.NewInt64Coin("umec", 50000)),
	"/metaearth.gravity.v1.MsgRequestBatch":          cosmostypes.NewCoins(cosmostypes.NewInt64Coin("umec", 50000)),
	"/metaearth.gravity.v1.MsgConfirmBatch":          cosmostypes.NewCoins(cosmostypes.NewInt64Coin("umec", 50000)),
	"/metaearth.gravity.v1.MsgSendToExternalClaim":   cosmostypes.NewCoins(cosmostypes.NewInt64Coin("umec", 50000)),
}

// TransactionExecutor 实现 relayer.Executor 接口，执行 Meta 链上的跨链交易
type TransactionExecutor struct {
	client    *Client
	gravityId string
	status    *relayer.ExecutorStatus
	errCh     chan error
	logger    *log.Logger

	signer     sign.CosethSigner
	accNumber  uint64
	sequence   atomic.Uint64
	minBalance *big.Int // 最小余额

	maxGasPrice *big.Int
	feeLimit    cosmostypes.Coins
	feeCalc     relayer.FeeCalculator
	txTracker   *chain.TxTracker // 交易跟踪器

	ctx    context.Context
	cancel context.CancelFunc
}

// NewTransactionExecutor 创建新的 ME 交易执行器
func NewTransactionExecutor(
	client *Client,
	signer sign.CosethSigner,
	minBalance *big.Int,
	maxGasPrice *big.Int,
	feeCalc relayer.FeeCalculator,
	txTracker *chain.TxTracker,
) *TransactionExecutor {
	return &TransactionExecutor{
		client:      client,
		signer:      signer,
		minBalance:  minBalance,
		maxGasPrice: maxGasPrice,
		feeCalc:     feeCalc,
		txTracker:   txTracker,
		logger:      log.WithComponent("meta-executor"),
	}
}

// Init 初始化执行器
func (e *TransactionExecutor) Init(errCh chan error) error {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.status = &relayer.ExecutorStatus{
		Name:    e.client.Name() + "-executor",
		Address: e.signer.CosethAddress().String(),
	}
	e.errCh = errCh

	// 检查签名器余额
	signerAddress := e.signer.CosethAddress().String()
	balance, err := e.client.GetBalance(signerAddress)
	if err != nil {
		return fmt.Errorf("failed to get balance from address %s: %w", balance, err)
	}
	if e.minBalance != nil && e.minBalance.Cmp(big.NewInt(0)) > 0 && balance.Cmp(e.minBalance) < 0 {
		return fmt.Errorf("insufficient balance from address %s: have %s, need at least %s", signerAddress, balance.String(), e.minBalance.String())
	}
	e.logger.Info("Executor meta balance check", map[string]any{
		"address": e.signer.CosethAddress().String(),
		"balance": balance.String(),
	})

	// 初始化账户信息
	account, err := e.client.GetAccountInfo(e.signer.CosethAddress().String())
	if err != nil {
		return fmt.Errorf("failed to get account info: %w", err)
	}
	e.accNumber = account.GetAccountNumber()
	e.sequence.Store(account.GetSequence())

	// 启动交易跟踪器
	e.txTracker.Start(errCh)

	e.logger.Info("Meta TransactionExecutor started", map[string]any{
		"address": e.signer.CosethAddress().String(),
		"nonce":   account.GetSequence(),
	})

	return nil
}

// Close 关闭执行器
func (e *TransactionExecutor) Close() error {
	e.logger.Debug("Meta TransactionExecutor closing")
	if e.cancel != nil {
		e.cancel()
	}

	// 停止交易跟踪器
	if e.txTracker != nil {
		e.txTracker.Stop()
	}

	e.logger.Info("Meta TransactionExecutor closed")
	return nil
}

// Status 返回执行器状态
func (e *TransactionExecutor) Status() relayer.ExecutorStatus {
	return *e.status
}

// Execute 执行单个消息
func (e *TransactionExecutor) Execute(msg relayer.Message) error {
	ctx, cancel := context.WithTimeout(e.ctx, e.client.timeout)
	defer cancel()

	switch m := msg.(type) {
	case *relayer.RelaySetConfirmMsg:
		return e.executeRelayerSetConfirmMsg(ctx, m)
	case *relayer.RelayerSetUpdateClaimMsg:
		return e.executeRelayerSetUpdateClaimMsg(ctx, m)
	case *relayer.AddBridgeTokenMsg:
		return e.executeAddBridgeTokenMsg(ctx, m)
	case *relayer.SendToMeMsg:
		return e.executeSendToMeMsg(ctx, m)
	case *relayer.CreateBatchMsg:
		return e.executeCreateBatchMsg(ctx, m)
	case *relayer.BatchConfirmMsg:
		return e.executeOutgoingBatchConfirmMsg(ctx, m)
	case *relayer.OutgoingBatchClaimMsg:
		return e.executeOutgoingBatchClaimMsg(ctx, m)
	default:
		return fmt.Errorf("unsupported message type: %T", msg)
	}
}

func (e *TransactionExecutor) executeRelayerSetConfirmMsg(ctx context.Context, msg *relayer.RelaySetConfirmMsg) error {
	e.logger.Debug("Executing update relay set message", map[string]any{
		"network":      msg.Network,
		"relayerNonce": msg.RelayerNonce,
	})

	resp, err := e.client.gravity.RelayerSetRequest(ctx, &gravitypes.QueryRelayerSetRequestRequest{
		ChainName: msg.Network,
		Nonce:     msg.RelayerNonce,
	})
	if err != nil {
		return fmt.Errorf("failed to get relayer set request: %w", err)
	}

	ethSigner, ok := e.signer.(sign.ETHSigner)
	if !ok {
		return fmt.Errorf("signer is not an ETHSigner")
	}
	checkpoint, err := resp.RelayerSet.GetCheckpoint(e.client.bridgeInfo.GravityId)
	if err != nil {
		return fmt.Errorf("failed to get checkpoint: %w", err)
	}

	signature, err := ethSigner.SignEthData(ctx, checkpoint)
	if err != nil {
		return fmt.Errorf("failed to sign relayer set data: %w", err)
	}

	gravityMsg := &gravitypes.MsgRelayerSetConfirm{
		Nonce:           msg.RelayerNonce,
		RelayerAddress:  e.signer.CosethAddress().String(),
		ExternalAddress: "",
		Signature:       hex.EncodeToString(signature),
		ChainName:       msg.Network,
	}

	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.sequence.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build ConfirmRelaySetMsg transaction: %w", err)
	}

	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if strings.Contains(err.Error(), briderr.ErrRelayerAlreadyConfirmed) {
			e.logger.Warn("Relayer set already exists, skipping relay set confirm", map[string]any{
				"RelayerNonce": msg.RelayerNonce,
			})
			return nil
		}

		e.logger.Error("Failed to send ConfirmRelaySetMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.sequence.Load(),
		})

		return fmt.Errorf("failed to send ConfirmRelaySetMsg transaction: %w", err)
	}

	e.logger.Info("ConfirmRelaySetMsg transaction sent", map[string]any{
		"txHash":  txHash,
		"relayer": e.signer.CosethAddress().String(),
		"nonce":   e.sequence.Load(),
	})

	return nil
}

// executeRelayerSetUpdateClaimMsg 执行中继器集合更新Claim消息
func (e *TransactionExecutor) executeRelayerSetUpdateClaimMsg(ctx context.Context, msg *relayer.RelayerSetUpdateClaimMsg) error {
	e.logger.Debug("Executing RelayerSetUpdateClaimMsg", map[string]any{
		"chainName":       msg.Network,
		"eventNonce":      msg.EventNonce,
		"relayerSetNonce": msg.RelayerSetNonce,
		"members":         msg.Relayers,
	})

	// 将地址字符串转换为 BridgeValidator 数组
	var members []gravitypes.BridgeValidator
	for i, addr := range msg.Relayers {
		members = append(members, gravitypes.BridgeValidator{
			Power:           msg.Powers[i],
			ExternalAddress: addr,
		})
	}

	// 构建 Gravity Msg
	gravityMsg := &gravitypes.MsgRelayerSetUpdateClaim{
		EventNonce:      msg.EventNonce,
		BlockHeight:     msg.BaseMsg.Height,
		RelayerSetNonce: msg.RelayerSetNonce,
		Members:         members,
		RelayerAddress:  e.signer.CosethAddress().String(),
		ChainName:       msg.Network,
	}

	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.sequence.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build RelayerSetUpdateClaimMsg transaction: %w", err)
	}

	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if ok, _ := briderr.AssetEventNonceTooLow(err); ok {
			e.logger.Warn("Relayer set update claim already exists, skipping execute", map[string]any{
				"eventNonce":      msg.EventNonce,
				"relayerSetNonce": msg.RelayerSetNonce,
			})
			return nil
		}

		e.logger.Error("Failed to build RelayerSetUpdateClaimMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.sequence.Load(),
		})

		return fmt.Errorf("failed to send RelayerSetUpdateClaimMsg transaction: %w", err)
	}

	e.logger.Info("RelayerSetUpdateClaimMsg transaction sent", map[string]any{
		"txHash":          txHash,
		"nonce":           e.sequence.Load(),
		"eventNonce":      msg.EventNonce,
		"relayerSetNonce": msg.RelayerSetNonce,
	})

	return nil
}

// executeAddBridgeTokenMsg 执行添加代币消息
func (e *TransactionExecutor) executeAddBridgeTokenMsg(ctx context.Context, msg *relayer.AddBridgeTokenMsg) error {
	e.logger.Debug("Executing AddBridgeTokenMsg", map[string]any{
		"token": msg.TokenContract,
		"nonce": msg.EventNonce,
	})

	// 构建 Gravity Msg
	gravityMsg := &gravitypes.MsgBridgeTokenClaim{
		EventNonce:     msg.EventNonce,
		BlockHeight:    msg.BlockHeight,
		TokenContract:  msg.TokenContract,
		Name:           msg.Name,
		Symbol:         msg.Symbol,
		Decimals:       uint64(msg.Decimals),
		RelayerAddress: e.signer.CosethAddress().String(),
		ChainName:      msg.Network,
	}

	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.sequence.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build AddBridgeTokenMsg transaction: %w", err)
	}

	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if ok, _ := briderr.AssetEventNonceTooLow(err); ok {
			e.logger.Warn("Bridge token claim already exists, skipping execute", map[string]any{
				"eventNonce":    msg.EventNonce,
				"tokenContract": msg.TokenContract,
			})
			return nil
		}

		e.logger.Error("Failed to build AddBridgeTokenMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.sequence.Load(),
		})

		return fmt.Errorf("failed to send AddBridgeTokenMsg transaction: %w", err)
	}

	e.logger.Info("AddBridgeTokenMsg transaction sent", map[string]any{
		"txHash": txHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeSendToMeMsg 执行跨入消息
func (e *TransactionExecutor) executeSendToMeMsg(ctx context.Context, msg *relayer.SendToMeMsg) error {
	e.logger.Debug("Executing SendToMeMsg", map[string]any{
		"token":    msg.TokenContract,
		"sender":   msg.Sender,
		"receiver": msg.Receiver,
		"amount":   msg.Amount,
		"nonce":    msg.EventNonce,
	})

	amount, ok := cosmostypes.NewIntFromString(msg.Amount)
	if !ok {
		return fmt.Errorf("invalid amount: %s", msg.Amount)
	}

	gravityMsg := &gravitypes.MsgSendToMeClaim{
		EventNonce:     msg.EventNonce,
		BlockHeight:    msg.BlockHeight,
		TokenContract:  msg.TokenContract,
		Amount:         amount,
		Sender:         msg.Sender,
		Receiver:       msg.Receiver,
		RelayerAddress: e.signer.CosethAddress().String(),
		ChainName:      msg.Network,
	}

	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.sequence.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build SendToMeMsg transaction: %w", err)
	}

	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息，跳过执行
		if ok, _ := briderr.AssetEventNonceTooLow(err); ok {
			e.logger.Warn("SendToMe claim already exists, skipping execute", map[string]any{
				"eventNonce":    msg.EventNonce,
				"tokenContract": msg.TokenContract,
			})
			return nil
		}

		e.logger.Error("Failed to build SendToMeMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.sequence.Load(),
		})

		return fmt.Errorf("failed to send SendToMeMsg transaction: %w", err)
	}

	e.logger.Info("SendToMeMsg transaction sent", map[string]any{
		"txHash": txHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeCreateBatchMsg 执行创建批次消息
func (e *TransactionExecutor) executeCreateBatchMsg(ctx context.Context, msg *relayer.CreateBatchMsg) error {
	e.logger.Debug("Executing CreateBatchMsg", map[string]any{})
	token := types.GetNetToken(msg.Network)

	// 计算最低费用
	// TODO: 和产品确定具体收费策略
	minFee, err := e.feeCalc.CalculateFee(token, big.NewFloat(0))
	if err != nil {
		return fmt.Errorf("failed to calculate minimum fee: %w", err)
	}
	e.logger.Debug("Calculated minimum fee", map[string]any{
		"minFee": minFee.String(),
	})

	singer, ok := e.signer.(sign.ETHSigner)
	if !ok {
		return fmt.Errorf("signer is not an ETHSigner")
	}
	feeReceive := singer.EthAddress().Hex()
	gravityMsg := &gravitypes.MsgRequestBatch{
		Sender:     e.signer.CosethAddress().String(),
		Denom:      msg.Token,
		MinimumFee: cosmostypes.NewIntFromBigInt(types.ToSmallestAmount(token, minFee)),
		FeeReceive: feeReceive,
		ChainName:  msg.Network,
		BaseFee:    cosmostypes.NewInt(1),
	}

	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.sequence.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build CreateBatchMsg transaction: %w", err)
	}

	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 没有可创建的盈利批次，跳过执行
		if strings.Contains(err.Error(), briderr.ErrBatchNotProfitable) {
			e.logger.Warn("No profitable batch to build in target", map[string]any{
				"network": msg.Network,
				"denom":   msg.Token,
				"sender":  e.signer.CosethAddress().String(),
			})
			return nil
		}

		e.logger.Error("Failed to build CreateBatchMsg transaction", map[string]any{
			"sender":  e.signer.CosethAddress().String(),
			"network": msg.Network,
			"denom":   msg.Token,
			"error":   err.Error(),
		})

		return fmt.Errorf("failed to send CreateBatchMsg transaction: %w", err)
	}

	e.logger.Info("CreateBatchMsg transaction sent", map[string]any{
		"txHash": txHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeOutgoingBatchConfirmMsg 执行创建批次确认消息
func (e *TransactionExecutor) executeOutgoingBatchConfirmMsg(ctx context.Context, msg *relayer.BatchConfirmMsg) error {
	e.logger.Debug("Executing OutgoingBatchConfirmMsg", map[string]any{
		"nonce":   msg.BatchNonce,
		"txIds":   msg.TxIds,
		"timeout": msg.BatchTimeout,
	})

	ethSigner, ok := e.signer.(sign.ETHSigner)
	if !ok {
		return fmt.Errorf("signer is not an ETHSigner")
	}
	batchResp, err := e.client.gravity.BatchRequestByNonce(ctx, &gravitypes.QueryBatchRequestByNonceRequest{
		ChainName:     msg.Network,
		TokenContract: msg.TokenContract,
		Nonce:         msg.BatchNonce,
	})
	if err != nil {
		return fmt.Errorf("failed to get batch request: %w", err)
	}
	checkpoint, err := batchResp.Batch.GetCheckpoint(e.client.bridgeInfo.GravityId)
	if err != nil {
		return fmt.Errorf("failed to get batch checkpoint: %w", err)
	}
	signature, err := ethSigner.SignEthData(ctx, checkpoint)
	if err != nil {
		return fmt.Errorf("failed to sign batch data: %w", err)
	}

	gravityMsg := &gravitypes.MsgConfirmBatch{
		Nonce:           msg.BatchNonce,
		TokenContract:   msg.TokenContract,
		RelayerAddress:  e.signer.CosethAddress().String(),
		ExternalAddress: ethSigner.EthAddress().Hex(),
		Signature:       hex.EncodeToString(signature),
		ChainName:       msg.Network,
	}

	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.sequence.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build OutgoingBatchConfirmMsg transaction: %w", err)
	}

	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if strings.Contains(err.Error(), briderr.ErrRelayerAlreadyConfirmed) {
			e.logger.Warn("Outgoing batch confirm already exists, skipping execute", map[string]any{
				"batchNonce":    msg.BatchNonce,
				"tokenContract": msg.TokenContract,
			})
			return nil
		}

		e.logger.Error("Failed to build OutgoingBatchConfirmMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.sequence.Load(),
		})

		return fmt.Errorf("failed to send OutgoingBatchConfirmMsg transaction: %w", err)
	}

	e.logger.Info("OutgoingBatchConfirmMsg transaction sent", map[string]any{
		"txHash": txHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeOutgoingBatchClaimMsg 执行批量跨出Claim消息
func (e *TransactionExecutor) executeOutgoingBatchClaimMsg(ctx context.Context, msg *relayer.OutgoingBatchClaimMsg) error {
	e.logger.Debug("Executing OutgoingBatchClaimMsg", map[string]any{
		"chainName":     msg.Network,
		"eventNonce":    msg.EventNonce,
		"batchNonce":    msg.BatchNonce,
		"tokenContract": msg.TokenContract,
		"blockHeight":   msg.BlockHeight,
	})

	// 构建 Gravity Msg
	gravityMsg := &gravitypes.MsgSendToExternalClaim{
		EventNonce:     msg.EventNonce,
		BlockHeight:    msg.BlockHeight,
		BatchNonce:     msg.BatchNonce,
		TokenContract:  msg.TokenContract,
		RelayerAddress: e.signer.CosethAddress().String(),
		ChainName:      msg.Network,
	}

	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.sequence.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build OutgoingBatchClaimMsg transaction: %w", err)
	}

	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if ok, _ := briderr.AssetEventNonceTooLow(err); ok {
			e.logger.Warn("Outgoing batch claim already exists, skipping execute", map[string]any{
				"eventNonce":    msg.EventNonce,
				"batchNonce":    msg.BatchNonce,
				"tokenContract": msg.TokenContract,
			})
			return nil
		}

		e.logger.Error("Failed to build OutgoingBatchClaimMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.sequence.Load(),
		})

		return fmt.Errorf("failed to send OutgoingBatchClaimMsg transaction: %w", err)
	}

	e.logger.Info("OutgoingBatchClaimMsg transaction sent", map[string]any{
		"txHash":      txHash,
		"nonce":       e.sequence.Load(),
		"eventNonce":  msg.EventNonce,
		"batchNonce":  msg.BatchNonce,
		"blockHeight": msg.BlockHeight,
	})

	return nil
}
