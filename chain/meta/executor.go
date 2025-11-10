package meta

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"sync/atomic"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	"github.com/st-chain/me-bridge/chain"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relayer"
	sign "github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/types"
	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// gasLimits 定义了不同交易类型的默认 Gas 限制
var gasLimits = map[string]uint64{
	"transfer": 21000,
	"BatchOut": 60000,
}

// TransactionExecutor 实现 relayer.Executor 接口，执行 Meta 链上的跨链交易
type TransactionExecutor struct {
	client    *Client
	gravityId string
	status    *relayer.ExecutorStatus
	errCh     chan error
	logger    *log.Logger

	signer     sign.CosmosSigner
	accNumber  uint64
	sequence   atomic.Uint64
	minBalance *big.Int // 最小余额

	maxGasPrice *big.Int
	gasLimit    uint64
	feeLimit    cosmostypes.Coins
	feeCalc     relayer.FeeCalculator
	txTracker   *chain.TxTracker // 交易跟踪器

	ctx    context.Context
	cancel context.CancelFunc
}

// NewTransactionExecutor 创建新的 ME 交易执行器
func NewTransactionExecutor(
	client *Client,
	cosmosSigner sign.CosmosSigner,
	minBalance *big.Int,
	maxGasPrice *big.Int,
	feeCalc relayer.FeeCalculator,
	txTracker *chain.TxTracker,
) *TransactionExecutor {
	status := &relayer.ExecutorStatus{
		Name: client.Name() + "-executor",
	}
	status.Nonce.Store(0)
	status.Height.Store(0)
	status.RelayerNonce.Store(0)
	status.EventNonce.Store(0)
	status.BatchNonce.Store(0)
	status.IsRunning.Store(false)

	return &TransactionExecutor{
		client:      client,
		status:      status,
		signer:      cosmosSigner,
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
	e.errCh = errCh

	// 检查签名器余额
	balance, err := e.client.GetBalance(e.signer.CosmosAddress().String())
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}
	if e.minBalance != nil && e.minBalance.Cmp(big.NewInt(0)) > 0 && balance.Cmp(e.minBalance) < 0 {
		return fmt.Errorf("insufficient balance: have %s, need at least %s", balance.String(), e.minBalance.String())
	}
	e.logger.Info("Executor BSC balance check", map[string]any{
		"address": e.signer.CosmosAddress().String(),
		"balance": balance.String(),
	})

	// 初始化签名器nonce
	accInfo, err := e.client.GetAccountInfo(e.signer.CosmosAddress().String())
	if err != nil {
		return fmt.Errorf("failed to get nonce: %w", err)
	}
	e.sequence.Store(accInfo.GetSequence())

	// 启动交易跟踪器
	e.txTracker.Start(errCh)

	e.logger.Info("BSC TransactionExecutor started", map[string]any{
		"address": e.signer.CosmosAddress().String(),
		"nonce":   accInfo.GetSequence(),
	})

	return nil
}

// Close 关闭执行器
func (e *TransactionExecutor) Close() error {
	if e.cancel != nil {
		e.cancel()
	}

	// 停止交易跟踪器
	if e.txTracker != nil {
		e.txTracker.Stop()
	}

	e.logger.Info("BSC TransactionExecutor closed")
	return nil
}

// Status 返回执行器状态
func (e *TransactionExecutor) Status() relayer.ExecutorStatus {
	return *e.status
}

// ObservedState 获取当前链上已确认的跨链消息状态
func (e *TransactionExecutor) ObservedState(network string) (height *big.Int, eventNonce uint64, err error) {
	ctx, cancel := context.WithTimeout(e.ctx, e.client.timeout)
	defer cancel()

	// TODO: 获取 eventNonce
	resp, err := e.client.gravity.LastObservedBlockHeight(ctx, &gravitypes.QueryLastObservedBlockHeightRequest{
		ChainName: network,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get last observed height: %w", err)
	}

	return new(big.Int).SetUint64(resp.ExternalBlockHeight), 0, nil
}

// Execute 执行单个消息
func (e *TransactionExecutor) Execute(msg relayer.Message) error {
	ctx, cancel := context.WithTimeout(e.ctx, e.client.timeout)
	defer cancel()

	switch m := msg.(type) {
	case relayer.RelaySetConfirmMsg:
		return e.executeRelayerSetConfirmMsg(ctx, m)
	case relayer.RelayerSetUpdateClaimMsg:
		return e.executeRelayerSetUpdateClaimMsg(ctx, m)
	case relayer.AddBridgeTokenMsg:
		return e.executeAddBridgeTokenMsg(ctx, m)
	case relayer.SendToMeMsg:
		return e.executeSendToMeMsg(ctx, m)
	case relayer.CreateBatchMsg:
		return e.executeCreateBatchMsg(ctx, m)
	case relayer.BatchConfirmMsg:
		return e.executeOutgoingBatchConfirmMsg(ctx, m)
	case relayer.OutgoingBatchClaimMsg:
		return e.executeOutgoingBatchClaimMsg(ctx, m)
	default:
		return fmt.Errorf("unsupported message type: %T", msg)
	}
}

// BuildTx 构建交易
func (e *TransactionExecutor) buildTx(ctx context.Context, msg cosmostypes.Msg) ([]byte, error) {
	// 创建 TxBuilder
	txConfig := authtx.NewTxConfig(nil, authtx.DefaultSignModes)
	txBuilder := txConfig.NewTxBuilder()

	// 设置消息
	if err := txBuilder.SetMsgs(msg); err != nil {
		return nil, fmt.Errorf("keysigner: failed to set message: %w", err)
	}

	// 设置手续费
	txBuilder.SetFeeAmount(e.feeLimit)
	txBuilder.SetGasLimit(e.gasLimit)

	// 设置签名模式
	signMode := txConfig.SignModeHandler().DefaultMode()

	// 准备签名数据
	signerData := authsigning.SignerData{
		ChainID:       e.client.chainID,
		AccountNumber: e.accNumber,
		Sequence:      e.sequence.Load(),
	}

	// 获取要签名的字节
	bytesToSign, err := txConfig.SignModeHandler().GetSignBytes(signMode, signerData, txBuilder.GetTx())
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to get sign bytes: %w", err)
	}

	// 对数据进行签名
	signature, err := e.signer.SignCosmosTx(ctx, bytesToSign)
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to sign cosmos tx: %w", err)
	}

	// 构建签名数据
	sigData := &signing.SingleSignatureData{
		SignMode:  signMode,
		Signature: signature,
	}

	sig := signing.SignatureV2{
		PubKey:   e.signer.CosmosPubKey(),
		Data:     sigData,
		Sequence: e.sequence.Load(),
	}

	// 设置签名
	if err = txBuilder.SetSignatures(sig); err != nil {
		return nil, fmt.Errorf("keysigner: failed to set signatures: %w", err)
	}

	// 编码交易
	txBytes, err := txConfig.TxEncoder()(txBuilder.GetTx())
	if err != nil {
		return nil, fmt.Errorf("keysigner: failed to encode tx: %w", err)
	}

	// 预执行检查：模拟交易执行，验证是否会成功
	gasUsed, simResult, err := e.client.SimulateTransaction(txBytes)
	if err != nil {
		return nil, fmt.Errorf("transaction simulation failed: %w", err)
	}

	// 检查是否有足够的 gas
	if gasUsed > e.gasLimit {
		e.logger.Warn("Simulated gas usage exceeds gas limit", map[string]any{
			"gasUsed":  gasUsed,
			"gasLimit": e.gasLimit,
		})
	}

	e.logger.Debug("Transaction simulation successful", map[string]any{
		"gasUsed":   gasUsed,
		"gasWanted": simResult.GasInfo.GasWanted,
	})

	return txBytes, nil
}

func (e *TransactionExecutor) sendTx(ctx context.Context, txBytes []byte) (txHash string, err error) {
	resp, err := e.client.tx.BroadcastTx(ctx, &txtypes.BroadcastTxRequest{
		TxBytes: txBytes,
		Mode:    txtypes.BroadcastMode_BROADCAST_MODE_SYNC,
	})
	if err != nil {
		e.logger.Error("Failed to submit batch transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return "", fmt.Errorf("failed to submit batch transaction: %w", err)
	}

	// 成功发送交易
	e.sequence.Add(1)

	// 跟踪交易
	e.txTracker.Track(resp.TxResponse.TxHash, e.signer.CosmosAddress().String(), e.sequence.Load())

	return resp.TxResponse.TxHash, nil
}

func (e *TransactionExecutor) executeRelayerSetConfirmMsg(ctx context.Context, msg relayer.RelaySetConfirmMsg) error {
	e.logger.Debug("Executing update relay set message", map[string]any{
		"nonce": msg.RelayerNonce,
	})

	resp, err := e.client.gravity.RelayerSetRequest(ctx, &gravitypes.QueryRelayerSetRequestRequest{
		ChainName: msg.Network,
		Nonce:     msg.RelayerNonce,
	})
	if err != nil {
		return fmt.Errorf("failed to get relayer set request: %w", err)
	}

	// TODO: 使用其他签名器
	ethSigner, ok := e.signer.(sign.ETHSigner)
	if !ok {
		return fmt.Errorf("signer is not an ETHSigner")
	}
	// TODO: 添加gravityId
	checkpoint, err := resp.RelayerSet.GetCheckpoint("gravityId")
	if err != nil {
		return fmt.Errorf("failed to get checkpoint: %w", err)
	}

	signature, err := ethSigner.SignEthData(ctx, checkpoint)
	if err != nil {
		return fmt.Errorf("failed to sign relayer set data: %w", err)
	}

	gravityMsg := &gravitypes.MsgRelayerSetConfirm{
		Nonce:           msg.RelayerNonce,
		RelayerAddress:  e.signer.CosmosAddress().String(),
		ExternalAddress: "",
		Signature:       hex.EncodeToString(signature),
		ChainName:       msg.Network,
	}

	txBytes, err := e.buildTx(ctx, gravityMsg)
	if err != nil {
		e.logger.Error("Failed to build ConfirmRelaySetMsg transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return fmt.Errorf("failed to build ConfirmRelaySetMsg transaction: %w", err)
	}

	txHash, err := e.sendTx(ctx, txBytes)
	if err != nil {
		return err
	}

	e.logger.Info("ConfirmRelaySet transaction sent", map[string]any{
		"txHash": txHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeRelayerSetUpdateClaimMsg 执行中继器集合更新Claim消息
func (e *TransactionExecutor) executeRelayerSetUpdateClaimMsg(ctx context.Context, msg relayer.RelayerSetUpdateClaimMsg) error {
	e.logger.Debug("Executing relayer set update claim message", map[string]any{
		"chainName":       msg.ChainName,
		"eventNonce":      msg.EventNonce,
		"relayerSetNonce": msg.RelayerSetNonce,
		"members":         msg.Members,
	})

	// 将地址字符串转换为 BridgeValidator 数组
	// 注意：这里假设 MsgRelayerSetUpdateClaim 需要 BridgeValidator 数组
	// 如果只需要地址数组，可以直接使用 msg.Members
	var members []gravitypes.BridgeValidator
	for _, addr := range msg.Members {
		members = append(members, gravitypes.BridgeValidator{
			Power:           0, // TODO: 从链上查询或事件中获取 power
			ExternalAddress: addr,
		})
	}

	// 构建 Gravity Msg
	gravityMsg := &gravitypes.MsgRelayerSetUpdateClaim{
		EventNonce:      msg.EventNonce,
		BlockHeight:     msg.BaseMsg.Height,
		RelayerSetNonce: msg.RelayerSetNonce,
		Members:         members,
		RelayerAddress:  e.signer.CosmosAddress().String(),
		ChainName:       msg.ChainName,
	}

	txBytes, err := e.buildTx(ctx, gravityMsg)
	if err != nil {
		e.logger.Error("Failed to build RelayerSetUpdateClaim transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return fmt.Errorf("failed to build RelayerSetUpdateClaim transaction: %w", err)
	}

	txHash, err := e.sendTx(ctx, txBytes)
	if err != nil {
		return err
	}

	e.logger.Info("RelayerSetUpdateClaim transaction sent", map[string]any{
		"txHash":          txHash,
		"nonce":           e.sequence.Load(),
		"eventNonce":      msg.EventNonce,
		"relayerSetNonce": msg.RelayerSetNonce,
	})

	return nil
}

// executeAddBridgeTokenMsg 执行添加代币消息
func (e *TransactionExecutor) executeAddBridgeTokenMsg(ctx context.Context, msg relayer.AddBridgeTokenMsg) error {
	e.logger.Debug("Executing add token message", map[string]any{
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
		Decimals:       msg.Decimals,
		RelayerAddress: e.signer.CosmosAddress().String(),
		ChainName:      msg.Network,
	}

	txBytes, err := e.buildTx(ctx, gravityMsg)
	if err != nil {
		e.logger.Error("Failed to build AddTokenMsg transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return fmt.Errorf("failed to build AddTokenMsg transaction: %w", err)
	}

	txHash, err := e.sendTx(ctx, txBytes)
	if err != nil {
		return err
	}

	e.logger.Info("SubmitBatch transaction sent", map[string]any{
		"txHash": txHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeSendToMeMsg 执行跨入消息
func (e *TransactionExecutor) executeSendToMeMsg(ctx context.Context, msg relayer.SendToMeMsg) error {
	e.logger.Debug("Executing batch out message", map[string]any{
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
		RelayerAddress: e.signer.CosmosAddress().String(),
		ChainName:      msg.Network,
	}

	txBytes, err := e.buildTx(ctx, gravityMsg)
	if err != nil {
		e.logger.Error("Failed to build SendInMsg transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return fmt.Errorf("failed to build SendInMsg transaction: %w", err)
	}

	txHash, err := e.sendTx(ctx, txBytes)
	if err != nil {
		return err
	}

	e.logger.Info("SubmitBatch transaction sent", map[string]any{
		"txHash": txHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeCreateBatchMsg 执行创建批次消息
func (e *TransactionExecutor) executeCreateBatchMsg(ctx context.Context, msg relayer.CreateBatchMsg) error {
	e.logger.Debug("Executing create batch message", map[string]any{})

	// TODO: 根据合约选择Token类型
	tokenType := types.TokenBNB

	// 计算最低费用
	minFee, err := e.feeCalc.CalculateFee(tokenType, big.NewFloat(0.1))
	if err != nil {
		return fmt.Errorf("failed to calculate minimum fee: %w", err)
	}

	gravityMsg := &gravitypes.MsgRequestBatch{
		Sender:     e.signer.CosmosAddress().String(),
		Denom:      msg.TokenContract,
		MinimumFee: cosmostypes.NewIntFromBigInt(types.GetBaseAmount(tokenType, minFee)),
		FeeReceive: e.signer.CosmosAddress().String(),
		ChainName:  msg.Network,
		BaseFee:    cosmostypes.NewInt(0),
	}

	txBytes, err := e.buildTx(ctx, gravityMsg)
	if err != nil {
		e.logger.Error("Failed to build RequestBatch transaction", map[string]any{
			"sender":  e.signer.CosmosAddress().String(),
			"network": msg.Network,
			"denom":   msg.TokenContract,
			"error":   err,
		})
		return fmt.Errorf("failed to build RequestBatch transaction: %w", err)
	}

	txResp, err := e.client.tx.BroadcastTx(ctx, &txtypes.BroadcastTxRequest{
		TxBytes: txBytes,
		Mode:    txtypes.BroadcastMode_BROADCAST_MODE_SYNC,
	})
	if err != nil {
		e.logger.Error("Failed to submit create batch transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return fmt.Errorf("failed to submit create batch transaction: %w", err)
	}

	// 成功发送交易
	e.sequence.Add(1)

	// 跟踪交易
	e.txTracker.Track(txResp.TxResponse.TxHash, e.signer.CosmosAddress().String(), e.sequence.Load())

	e.logger.Info("CreateBatch transaction sent", map[string]any{
		"txHash": txResp.TxResponse.TxHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeOutgoingBatchConfirmMsg 执行创建批次确认消息
func (e *TransactionExecutor) executeOutgoingBatchConfirmMsg(ctx context.Context, msg relayer.BatchConfirmMsg) error {
	e.logger.Debug("Executing create batch message", map[string]any{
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
	checkpoint, err := batchResp.Batch.GetCheckpoint(e.gravityId) // TODO: 添加 gravityId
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
		RelayerAddress:  e.signer.CosmosAddress().String(),
		ExternalAddress: ethSigner.EthAddress().Hex(),
		Signature:       hex.EncodeToString(signature),
		ChainName:       msg.Network,
	}

	txBytes, err := e.buildTx(ctx, gravityMsg)
	if err != nil {
		e.logger.Error("Failed to build CreateBatchMsg transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return fmt.Errorf("failed to build CreateBatchMsg transaction: %w", err)
	}

	txResp, err := e.client.tx.BroadcastTx(ctx, &txtypes.BroadcastTxRequest{
		TxBytes: txBytes,
		Mode:    txtypes.BroadcastMode_BROADCAST_MODE_SYNC,
	})
	if err != nil {
		e.logger.Error("Failed to submit create batch transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return fmt.Errorf("failed to submit create batch transaction: %w", err)
	}

	//
	e.sequence.Add(1)

	// 跟踪交易
	e.txTracker.Track(txResp.TxResponse.TxHash, e.signer.CosmosAddress().String(), e.sequence.Load())

	e.logger.Info("CreateBatch transaction sent", map[string]any{
		"txHash": txResp.TxResponse.TxHash,
		"nonce":  e.sequence.Load(),
	})

	return nil
}

// executeOutgoingBatchClaimMsg 执行批量跨出Claim消息
func (e *TransactionExecutor) executeOutgoingBatchClaimMsg(ctx context.Context, msg relayer.OutgoingBatchClaimMsg) error {
	e.logger.Debug("Executing outgoing batch claim message", map[string]any{
		"chainName":     msg.ChainName,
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
		RelayerAddress: e.signer.CosmosAddress().String(),
		ChainName:      msg.ChainName,
	}

	txBytes, err := e.buildTx(ctx, gravityMsg)
	if err != nil {
		e.logger.Error("Failed to build SendToExternalClaim transaction", map[string]any{
			"error": err,
			"nonce": e.sequence.Load(),
		})
		return fmt.Errorf("failed to build SendToExternalClaim transaction: %w", err)
	}

	txHash, err := e.sendTx(ctx, txBytes)
	if err != nil {
		return err
	}

	e.logger.Info("SendToExternalClaim transaction sent", map[string]any{
		"txHash":      txHash,
		"nonce":       e.sequence.Load(),
		"eventNonce":  msg.EventNonce,
		"batchNonce":  msg.BatchNonce,
		"blockHeight": msg.BlockHeight,
	})

	return nil
}
