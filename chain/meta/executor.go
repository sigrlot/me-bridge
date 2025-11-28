package meta

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"os"
	"strings"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/st-chain/me-bridge/chain"
	briderr "github.com/st-chain/me-bridge/errors"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	sign "github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/types"
	"github.com/st-chain/me-bridge/utils/address"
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
		logger:      log.WithComponent(fmt.Sprintf("meta-executor(%s)", client.Name())),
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
	e.status.Nonce.Store(account.GetSequence())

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

	var err error
	switch m := msg.(type) {
	case *relayer.RelaySetConfirmMsg:
		err = e.executeRelayerSetConfirmMsg(ctx, m)
	case *relayer.RelayerSetUpdateClaimMsg:
		err = e.executeRelayerSetUpdateClaimMsg(ctx, m)
	case *relayer.AddBridgeTokenMsg:
		err = e.executeAddBridgeTokenMsg(ctx, m)
	case *relayer.SendToMeMsg:
		err = e.executeSendToMeMsg(ctx, m)
	case *relayer.CreateBatchMsg:
		err = e.executeCreateBatchMsg(ctx, m)
	case *relayer.BatchConfirmMsg:
		err = e.executeOutgoingBatchConfirmMsg(ctx, m)
	case *relayer.OutgoingBatchClaimMsg:
		err = e.executeOutgoingBatchClaimMsg(ctx, m)
	default:
		err = fmt.Errorf("unsupported message type: %T", msg)
	}

	// 处理非业务层面导致的交易错误
	return e.client.HandleTxError(err)
}

func (e *TransactionExecutor) executeRelayerSetConfirmMsg(ctx context.Context, msg *relayer.RelaySetConfirmMsg) error {
	e.logger.Debug("Executing RelaySetConfirmMsg", map[string]any{
		"network":      msg.Network,
		"relayerNonce": msg.RelayerNonce,
	})

	// 获取中继器集合检查点
	relayersResp, err := e.client.gravity.RelayerSetRequest(ctx, &gravitypes.QueryRelayerSetRequestRequest{
		ChainName: msg.Network,
		Nonce:     msg.RelayerNonce,
	})
	if err != nil {
		return fmt.Errorf("failed to get relayer set request: %w", err)
	}

	checkpoint, err := relayersResp.RelayerSet.GetCheckpoint(e.client.bridgeInfo.GravityId)
	if err != nil {
		return fmt.Errorf("failed to get checkpoint: %w", err)
	}

	// 构建中继器集合签名
	var signature []byte
	var externalAddress string
	switch msg.Network {
	case "bsc":
		ethSigner, ok := e.signer.(sign.ETHSigner)
		if !ok {
			return fmt.Errorf("signer is not an ETHSigner")
		}
		externalAddress = ethSigner.EthAddress().Hex()
		signature, err = ethSigner.SignEthData(ctx, checkpoint)
		if err != nil {
			return fmt.Errorf("failed to sign relayer set data: %w", err)
		}
	case "tron":
		tronSigner, ok := e.signer.(sign.TronSigner)
		if !ok {
			return fmt.Errorf("signer is not a TronSigner")
		}
		externalAddress = tronSigner.TronAddress().String()
		signature, err = tronSigner.SignTronData(ctx, checkpoint)
		if err != nil {
			return fmt.Errorf("failed to sign relayer set data: %w", err)
		}
	}

	// 构建消息
	gravityMsg := &gravitypes.MsgRelayerSetConfirm{
		Nonce:           msg.RelayerNonce,
		RelayerAddress:  e.signer.CosethAddress().String(),
		ExternalAddress: externalAddress,
		Signature:       hex.EncodeToString(signature),
		ChainName:       msg.Network,
	}

	// 构建交易
	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.status.Nonce.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build RelayerSetConfirm transaction: %w", err)
	}

	// 发送交易（预执行）
	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if strings.Contains(err.Error(), briderr.ErrRelayerAlreadyConfirmed) {
			e.logger.Warn("Relayer set already exists, skipping relay set confirm", map[string]any{
				"RelayerNonce": msg.RelayerNonce,
			})
			return nil
		}
		// 存在缺漏的消息（通常为链上交易失败引起），需要删除本地块高缓存，从链上状态恢复
		// TODO: 按链上逻辑，交易可以通过？

		e.logger.Error("Failed to send ConfirmRelaySetMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.status.Nonce.Load(),
		})

		return fmt.Errorf("failed to send ConfirmRelaySetMsg transaction: %w", err)
	}

	// 记录日志
	e.logger.Info("ConfirmRelaySetMsg transaction sent", map[string]any{
		"txHash":          txHash,
		"nonce":           e.status.Nonce.Load(),
		"network":         msg.Network,
		"relayerSetNonce": msg.RelayerNonce,
		"relayer":         e.signer.CosethAddress().String(),
	})

	// 跟踪交易
	e.txTracker.Track(txHash, e.signer.CosethAddress().String(), e.status.Nonce.Load())
	e.status.Nonce.Add(1)

	return nil
}

// executeRelayerSetUpdateClaimMsg 执行中继器集合更新Claim消息
func (e *TransactionExecutor) executeRelayerSetUpdateClaimMsg(ctx context.Context, msg *relayer.RelayerSetUpdateClaimMsg) error {
	e.logger.Debug("Executing RelayerSetUpdateClaimMsg", map[string]any{
		"eventNonce":      msg.EventNonce,
		"network":         msg.Network,
		"relayerSetNonce": msg.RelayerSetNonce,
	})

	var relayerMembers []gravitypes.BridgeValidator
	for i, addr := range msg.Relayers {
		relayerMembers = append(relayerMembers, gravitypes.BridgeValidator{
			Power:           msg.Powers[i],
			ExternalAddress: addr,
		})
	}

	// 构建消息
	gravityMsg := &gravitypes.MsgRelayerSetUpdateClaim{
		EventNonce:      msg.EventNonce,
		BlockHeight:     msg.BaseMsg.Height,
		RelayerSetNonce: msg.RelayerSetNonce,
		Members:         relayerMembers,
		RelayerAddress:  e.signer.CosethAddress().String(),
		ChainName:       msg.Network,
	}

	// 构建交易
	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.status.Nonce.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build RelayerSetUpdateClaimMsg transaction: %w", err)
	}

	// 发送交易（预执行）
	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if briderr.AssetEventNonceTooLow(err) {
			e.logger.Warn("Relayer set update claim already exists, skipping execute", map[string]any{
				"eventNonce":      msg.EventNonce,
				"relayerSetNonce": msg.RelayerSetNonce,
			})
			return nil
		}
		// 存在缺漏的消息（通常为链上交易失败引起），需要删除本地块高缓存，从链上状态恢复
		if briderr.AssetEventNonceTooHeight(err) {
			e.logger.Warn("Relayer set update claim failed due to nonce too high, clearing local height cache", map[string]any{
				"eventNonce":      msg.EventNonce,
				"relayerSetNonce": msg.RelayerSetNonce,
			})
			os.Remove(CachePath) // 删除本地块高缓存
		}

		e.logger.Error("Failed to build RelayerSetUpdateClaimMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.status.Nonce.Load(),
		})

		return fmt.Errorf("failed to send RelayerSetUpdateClaimMsg transaction: %w", err)
	}

	// 记录日志
	e.logger.Info("RelayerSetUpdateClaimMsg transaction sent", map[string]any{
		"txHash":          txHash,
		"nonce":           e.status.Nonce.Load(),
		"eventNonce":      msg.EventNonce,
		"network":         msg.Network,
		"relayerSetNonce": msg.RelayerSetNonce,
	})

	// 跟踪交易
	e.txTracker.Track(txHash, e.signer.CosethAddress().String(), e.status.Nonce.Load())
	e.status.Nonce.Add(1)

	return nil
}

// executeAddBridgeTokenMsg 执行添加代币消息
func (e *TransactionExecutor) executeAddBridgeTokenMsg(ctx context.Context, msg *relayer.AddBridgeTokenMsg) error {
	e.logger.Debug("Executing AddBridgeTokenMsg", map[string]any{
		"eventNonce": msg.EventNonce,
		"network":    msg.Network,
		"token":      msg.TokenContract,
		"symbol":     msg.Symbol,
	})

	// 构建消息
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

	// 构建交易
	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.status.Nonce.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build AddBridgeTokenMsg transaction: %w", err)
	}

	// 发送交易（预执行）
	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if briderr.AssetEventNonceTooLow(err) {
			e.logger.Warn("Bridge token claim already exists, skipping execute", map[string]any{
				"eventNonce":    msg.EventNonce,
				"tokenContract": msg.TokenContract,
			})
			return nil
		}
		// 存在缺漏的消息（通常为链上交易失败引起），需要删除本地块高缓存，从链上状态恢复
		if briderr.AssetEventNonceTooHeight(err) {
			e.logger.Warn("Relayer set update claim failed due to nonce too high, clearing local height cache", map[string]any{
				"eventNonce":    msg.EventNonce,
				"tokenContract": msg.TokenContract,
			})
			os.Remove(CachePath) // 删除本地块高缓存
		}

		e.logger.Error("Failed to build AddBridgeTokenMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.status.Nonce.Load(),
		})

		return fmt.Errorf("failed to send AddBridgeTokenMsg transaction: %w", err)
	}

	// 记录日志
	e.logger.Info("AddBridgeTokenMsg transaction sent", map[string]any{
		"txHash":     txHash,
		"nonce":      e.status.Nonce.Load(),
		"eventNonce": msg.EventNonce,
		"network":    msg.Network,
		"token":      msg.TokenContract,
		"symbol":     msg.Symbol,
	})

	// 跟踪交易
	e.txTracker.Track(txHash, e.signer.CosethAddress().String(), e.status.Nonce.Load())
	e.status.Nonce.Add(1)

	return nil
}

// executeSendToMeMsg 执行跨入消息
func (e *TransactionExecutor) executeSendToMeMsg(ctx context.Context, msg *relayer.SendToMeMsg) error {
	e.logger.Debug("Executing SendToMeMsg", map[string]any{
		"eventNonce": msg.EventNonce,
		"token":      msg.TokenContract,
		"sender":     msg.Sender,
		"receiver":   msg.Receiver,
		"amount":     msg.Amount,
	})

	amount, ok := cosmostypes.NewIntFromString(msg.Amount)
	if !ok {
		return fmt.Errorf("invalid amount: %s", msg.Amount)
	}

	// 构建消息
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

	// 构建交易
	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.status.Nonce.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build SendToMeMsg transaction: %w", err)
	}

	// 发送交易（预执行）
	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息，跳过执行
		if briderr.AssetEventNonceTooLow(err) {
			e.logger.Warn("SendToMe claim already exists, skipping execute", map[string]any{
				"eventNonce":    msg.EventNonce,
				"tokenContract": msg.TokenContract,
			})
			return nil
		}
		// 存在缺漏的消息（通常为链上交易失败引起），需要删除本地块高缓存，从链上状态恢复
		if briderr.AssetEventNonceTooHeight(err) {
			e.logger.Warn("SendToMe claim failed due to nonce too high, clearing local height cache", map[string]any{
				"eventNonce":    msg.EventNonce,
				"tokenContract": msg.TokenContract,
			})
			os.Remove(CachePath) // 删除本地块高缓存
		}

		e.logger.Error("Failed to build SendToMeMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.status.Nonce.Load(),
		})

		return fmt.Errorf("failed to send SendToMeMsg transaction: %w", err)
	}

	// 记录日志
	e.logger.Info("SendToMeMsg transaction sent", map[string]any{
		"txHash":     txHash,
		"nonce":      e.status.Nonce.Load(),
		"eventNonce": msg.EventNonce,
		"token":      msg.TokenContract,
		"sender":     msg.Sender,
		"receiver":   msg.Receiver,
		"amount":     msg.Amount,
	})

	// 跟踪交易
	e.txTracker.Track(txHash, e.signer.CosethAddress().String(), e.status.Nonce.Load())
	e.status.Nonce.Add(1)

	return nil
}

// executeCreateBatchMsg 执行创建批次消息
func (e *TransactionExecutor) executeCreateBatchMsg(ctx context.Context, msg *relayer.CreateBatchMsg) error {
	e.logger.Debug("Executing CreateBatchMsg", map[string]any{
		"network": msg.Network,
		"token":   msg.Token,
	})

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

	// 根据网络确定费用接收地址
	var feeReceive string
	switch msg.Network {
	case "bsc":
		singer, ok := e.signer.(sign.ETHSigner)
		if !ok {
			return fmt.Errorf("signer is not an ETHSigner")
		}
		feeReceive = singer.EthAddress().Hex()
	case "tron":
		singer, ok := e.signer.(sign.TronSigner)
		if !ok {
			return fmt.Errorf("signer is not a TronSigner")
		}
		feeReceive = singer.TronAddress().String()
	default:
		return fmt.Errorf("unsupported network: %s", msg.Network)
	}

	// 构建消息
	gravityMsg := &gravitypes.MsgRequestBatch{
		Sender:     e.signer.CosethAddress().String(),
		Denom:      msg.Token,
		MinimumFee: cosmostypes.NewIntFromBigInt(types.ToSmallestAmount(token, minFee)),
		FeeReceive: feeReceive,
		ChainName:  msg.Network,
		BaseFee:    cosmostypes.NewIntFromBigInt(types.ToSmallestAmount(token, big.NewFloat(5))),
	}

	// 构建交易
	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.status.Nonce.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build CreateBatchMsg transaction: %w", err)
	}

	// 发送交易（预执行）
	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 没有可创建的盈利批次，跳过执行
		if strings.Contains(err.Error(), briderr.ErrBatchNotProfitable) {
			e.logger.Warn("No profitable batch to build in target, skipping execute CreateBatchMsg", map[string]any{
				"network": msg.Network,
				"denom":   msg.Token,
				"sender":  e.signer.CosethAddress().String(),
			})
			return nil
		}
		// 没有选中交易
		if strings.Contains(err.Error(), briderr.ErrNoBatchTxSelected) {
			e.logger.Warn("No batch tx selected, skipping execute CreateBatchMsg", map[string]any{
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

	// 记录日志
	e.logger.Info("CreateBatchMsg transaction sent", map[string]any{
		"txHash":  txHash,
		"nonce":   e.status.Nonce.Load(),
		"network": msg.Network,
		"token":   msg.Token,
	})

	// 跟踪交易
	e.txTracker.Track(txHash, e.signer.CosethAddress().String(), e.status.Nonce.Load())
	e.status.Nonce.Add(1)

	return nil
}

// executeOutgoingBatchConfirmMsg 执行创建批次确认消息
func (e *TransactionExecutor) executeOutgoingBatchConfirmMsg(ctx context.Context, msg *relayer.BatchConfirmMsg) error {
	e.logger.Debug("Executing OutgoingBatchConfirmMsg", map[string]any{
		"network":    msg.Network,
		"batchNonce": msg.BatchNonce,
		"token":      msg.TokenContract,
	})

	// 获取batch检查点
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

	// 构造签名
	var externalAddress string
	var signature []byte
	switch msg.Network {
	case "bsc":
		ethSigner, ok := e.signer.(sign.ETHSigner)
		if !ok {
			return fmt.Errorf("signer is not an ETHSigner")
		}
		signature, err = ethSigner.SignEthData(ctx, checkpoint)
		if err != nil {
			return fmt.Errorf("failed to sign batch data: %w", err)
		}
		externalAddress = ethSigner.EthAddress().Hex()
	case "tron":
		tronSigner, ok := e.signer.(sign.TronSigner)
		if !ok {
			return fmt.Errorf("signer is not a TronSigner")
		}
		signature, err = tronSigner.SignTronData(ctx, checkpoint)
		if err != nil {
			return fmt.Errorf("failed to sign batch data: %w", err)
		}
		addrbyte := tronSigner.TronAddress().Bytes()
		externalAddress = address.BytesToTronBase58(addrbyte)
	default:
		return fmt.Errorf("unsupported network: %s", msg.Network)
	}

	// 构建消息
	signstr := hex.EncodeToString(signature)
	gravityMsg := &gravitypes.MsgConfirmBatch{
		Nonce:           msg.BatchNonce,
		TokenContract:   msg.TokenContract,
		RelayerAddress:  e.signer.CosethAddress().String(),
		ExternalAddress: externalAddress,
		Signature:       signstr,
		ChainName:       msg.Network,
	}

	// 构建交易
	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.status.Nonce.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build OutgoingBatchConfirmMsg transaction: %w", err)
	}

	// 发送交易（预执行）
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
			"nonce": e.status.Nonce.Load(),
		})

		return fmt.Errorf("failed to send OutgoingBatchConfirmMsg transaction: %w", err)
	}

	// 打印日志
	e.logger.Info("OutgoingBatchConfirmMsg transaction sent", map[string]any{
		"txHash":     txHash,
		"nonce":      e.status.Nonce.Load(),
		"network":    msg.Network,
		"batchNonce": msg.BatchNonce,
		"token":      msg.TokenContract,
	})

	// 跟踪交易
	e.txTracker.Track(txHash, e.signer.CosethAddress().String(), e.status.Nonce.Load())
	e.status.Nonce.Add(1)

	return nil
}

// executeOutgoingBatchClaimMsg 执行批量跨出Claim消息
func (e *TransactionExecutor) executeOutgoingBatchClaimMsg(ctx context.Context, msg *relayer.OutgoingBatchClaimMsg) error {
	e.logger.Debug("Executing OutgoingBatchClaimMsg", map[string]any{
		"network":    msg.Network,
		"eventNonce": msg.EventNonce,
		"batchNonce": msg.BatchNonce,
		"token":      msg.TokenContract,
	})

	// 构建消息
	gravityMsg := &gravitypes.MsgSendToExternalClaim{
		EventNonce:     msg.EventNonce,
		BlockHeight:    msg.BlockHeight,
		BatchNonce:     msg.BatchNonce,
		TokenContract:  msg.TokenContract,
		RelayerAddress: e.signer.CosethAddress().String(),
		ChainName:      msg.Network,
	}

	// 构建交易
	signDoc, err := e.client.BuildTx(
		e.signer.CosethPubKey(),
		e.accNumber,
		e.status.Nonce.Load(),
		[]cosmostypes.Msg{gravityMsg},
	)
	if err != nil {
		return fmt.Errorf("failed to build OutgoingBatchClaimMsg transaction: %w", err)
	}

	// 发送交易（预执行）
	txHash, err := e.client.SendTx(signDoc, e.signer)
	if err != nil {
		// 已经中继过该消息
		if briderr.AssetEventNonceTooLow(err) {
			e.logger.Warn("Outgoing batch claim already exists, skipping execute", map[string]any{
				"eventNonce":    msg.EventNonce,
				"batchNonce":    msg.BatchNonce,
				"tokenContract": msg.TokenContract,
			})
			return nil
		}
		// 存在缺漏的消息（通常为链上交易失败引起），需要删除本地块高缓存，从链上状态恢复
		if briderr.AssetEventNonceTooHeight(err) {
			e.logger.Warn("Outgoing batch claim failed due to nonce too high, clearing local height cache", map[string]any{
				"eventNonce":    msg.EventNonce,
				"batchNonce":    msg.BatchNonce,
				"tokenContract": msg.TokenContract,
			})
			os.Remove(CachePath) // 删除本地块高缓存
		}

		e.logger.Error("Failed to build OutgoingBatchClaimMsg transaction", map[string]any{
			"error": err.Error(),
			"nonce": e.status.Nonce.Load(),
		})

		return fmt.Errorf("failed to send OutgoingBatchClaimMsg transaction: %w", err)
	}

	// 记录日志
	e.logger.Info("OutgoingBatchClaimMsg transaction sent", map[string]any{
		"txHash":     txHash,
		"nonce":      e.status.Nonce.Load(),
		"eventNonce": msg.EventNonce,
		"batchNonce": msg.BatchNonce,
		"network":    msg.Network,
		"token":      msg.TokenContract,
	})

	// 跟踪交易
	e.txTracker.Track(txHash, e.signer.CosethAddress().String(), e.status.Nonce.Load())
	e.status.Nonce.Add(1)

	return nil
}
