package types

import (
	"context"
	"fmt"
)

type ErrorHandler interface {
	HandleError(ctx context.Context, err error, metadata map[string]interface{}) error
}

var (
	ErrNotEnoughConfirmations = fmt.Errorf("not enough confirmations")       // 签名数量不足
	ErrNodeLagging            = fmt.Errorf("node is lagging behind cluster") // 节点块高落后

	

	// 合约错误
	// ErrInvalidTokenAddress                = fmt.Errorf("Invalid token address")
	// ErrBridgeTokenAlreadyExists           = fmt.Errorf("Bridge token already exists")
	// ErrBridgeTokenNotExists               = fmt.Errorf("Bridge token doesn't exists")
	// ErrBridgeTokenAlreadyPaused           = fmt.Errorf("Bridge token already paused")
	// ErrBridgeTokenAlreadyActived          = fmt.Errorf("Bridge token already actived")
	// ErrAmountShouldBeGreaterThanMin       = fmt.Errorf("amount should be greater than min")
	// ErrAmountShouldBeLessThanMax          = fmt.Errorf("amount should be less than max")
	// ErrUnsupportedTokenAddress            = fmt.Errorf("Unsupported token address")
	// ErrTokenWasPaused                     = fmt.Errorf("token was paused")
	// ErrMalformedCurrentRelayerSet         = fmt.Errorf("Malformed current relayer set")
	// ErrMalformedNewRelayerSet             = fmt.Errorf("Malformed new relayer set")
	// ErrSuppliedRelayersNotMatchCheckpoint = fmt.Errorf("Supplied current relayers and powers do not match checkpoint.")
	// ErrSubmittedRelayerSetNotEnoughPower  = fmt.Errorf("Submitted relayer set signatures do not have enough power.")
	// ErrNewRelayerSetNonceMustBeGreater    = fmt.Errorf("New relayer set nonce must be greater than the current nonce")
	// ErrMalformedBatchOfTransactions       = fmt.Errorf("Malformed batch of transactions.")
	// ErrBatchTimeoutMustBeGreater          = fmt.Errorf("Batch timeout must be greater than the current block height.")
	// ErrNewBatchNonceMustBeGreater         = fmt.Errorf("New batch nonce must be greater than the current nonce.")
	// ErrTokenNotMatchAmount                = fmt.Errorf("Token not match amount")
	// ErrAssetTypeNotSupport                = fmt.Errorf("Asset type not support")
	// ErrAmountShouldBeGreaterThanZero      = fmt.Errorf("amount should be greater than zero")
	// ErrRelayerSignatureNotMatch           = fmt.Errorf("Relayer signature does not match.")
)
