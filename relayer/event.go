package relayer

type RelaySetUpdateEvent struct {
	Network      string `json:"network"`
	RelayerNonce uint64 `json:"relayer_nonce"`
	RelayerCount uint64 `json:"relayer_count"`
}

type RelaySetConfirmEvent struct {
	Network      string `json:"network"`
	RelayerNonce uint64 `json:"relayer_nonce"` // 额外添加，非事件原生字段
	Sender       string `json:"sender"`
}

type AddBridgeTokenEvent struct {
	EventNonce    uint64 `json:"event_nonce"`
	Name          string `json:"name"`
	Symbol        string `json:"symbol"`
	Decimals      uint64 `json:"decimals"`
	TokenContract string `json:"token_contract"`
}

type SendToMeEvent struct {
	EventNonce    uint64 `json:"event_nonce"`
	Sender        string `json:"sender"`
	Receiver      string `json:"receiver"`
	Amount        string `json:"amount"`
	TokenContract string `json:"token_contract"`
}

type OutgoingBatchEvent struct {
	Network      string `json:"network"`
	BatchNonce   uint64 `json:"batch_nonce"`
	TxIds        string `json:"tx_ids"`
	BatchTimeout uint64 `json:"batch_timeout"`
}

type OutgoingBatchConfirmEvent struct {
	Network       string `json:"network"`
	BatchNonce    uint64 `json:"batch_nonce"`
	Sender        string `json:"sender"`
	TokenContract string `json:"token_contract"`
}
