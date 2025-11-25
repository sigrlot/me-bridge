package errors

var (
	// 合约错误
	ErrInvalidTokenAddress                = "Invalid token address"
	ErrBridgeTokenAlreadyExists           = "Bridge token already exists"
	ErrBridgeTokenNotExists               = "Bridge token doesn't exists"
	ErrBridgeTokenAlreadyPaused           = "Bridge token already paused"
	ErrBridgeTokenAlreadyActived          = "Bridge token already actived"
	ErrAmountShouldBeGreaterThanMin       = "amount should be greater than min"
	ErrAmountShouldBeLessThanMax          = "amount should be less than max"
	ErrUnsupportedTokenAddress            = "Unsupported token address"
	ErrTokenWasPaused                     = "token was paused"
	ErrMalformedCurrentRelayerSet         = "Malformed current relayer set"
	ErrMalformedNewRelayerSet             = "Malformed new relayer set"
	ErrSuppliedRelayersNotMatchCheckpoint = "Supplied current relayers and powers do not match checkpoint."
	ErrSubmittedRelayerSetNotEnoughPower  = "Submitted relayer set signatures do not have enough power."
	ErrNewRelayerSetNonceMustBeGreater    = "New relayer set nonce must be greater than the current nonce"
	ErrMalformedBatchOfTransactions       = "Malformed batch of transactions."
	ErrBatchTimeoutMustBeGreater          = "Batch timeout must be greater than the current block height."
	ErrNewBatchNonceMustBeGreater         = "New batch nonce must be greater than the current nonce."
	ErrTokenNotMatchAmount                = "Token not match amount"
	ErrAssetTypeNotSupport                = "Asset type not support"
	ErrAmountShouldBeGreaterThanZero      = "amount should be greater than zero"
	ErrRelayerSignatureNotMatch           = "Relayer signature does not match."

	// 模块错误
	ErrBatchNotProfitable      = "new batch would not be more profitable" // 批次不够盈利
	ErrNoBatchTxSelected       = "no batch tx selected"                   // 没有选中交易
	ErrNonContinuousEventNonce = "non continuous event nonce"             // 事件 nonce 不连续
	ErrRelayerAlreadyConfirmed = "relayer already confirmed"              // confirme 已存在
)
