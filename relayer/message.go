package relayer

type NonceType string

const (
	RelayerNonceType NonceType = "RelayerNonce"
	EventNonceType   NonceType = "EventNonce"
	BatchNonceType   NonceType = "BatchNonce"
)

// Message 通用消息接口
type Message interface {
	// GetNonce 返回消息的nonce类型和值
	GetNonce() (nonceType NonceType, nonce uint64)

	// Verify 验证消息内容是否合法
	Verify() bool
}

type BaseMessage struct {
	Network string `json:"network"`
	Height  uint64 `json:"Height"`
	TxHash  string `json:"tx_hash"`
}

// RelaySetConfirmMsg 代表中继器集合更新的确认消息
type RelaySetConfirmMsg struct {
	BaseMsg  BaseMessage
	RawEvent *RelaySetUpdateEvent `json:"raw_data"`

	Network      string `json:"network"`
	RelayerNonce uint64 `json:"relayer_nonce"`
	Len          uint64 `json:"len"`
}

func (m RelaySetConfirmMsg) GetNonce() (NonceType, uint64) {
	return RelayerNonceType, m.RelayerNonce
}

func (m RelaySetConfirmMsg) Verify() bool {
	return m.Network != "" && m.Len > 0
}

// RelaySetUpdateMsg 代表中继器集合更新消息
type RelaySetUpdateMsg struct {
	BaseMsg  BaseMessage
	RawEvent *RelaySetConfirmEvent `json:"raw_data"`

	// 交易参数
	CurrentRelayers     []string `json:"current_relayers"`
	CurrentRelayerNonce uint64   `json:"current_relayer_nonce"`
	CurrentPowers       []uint64 `json:"current_powers"`

	NewRelayers     []string   `json:"new_relayers"`
	NewRelayerNonce uint64     `json:"new_relayer_nonce"`
	NewPowers       []uint64   `json:"new_powers"`
	Vs              []uint8    `json:"vs"`
	Rs              [][32]byte `json:"rs"`
	Ss              [][32]byte `json:"ss"`
}

func (m RelaySetUpdateMsg) GetNonce() (NonceType, uint64) {
	return RelayerNonceType, 0
}

func (m RelaySetUpdateMsg) Verify() bool {
	dataValid := m.RawEvent != nil && m.RawEvent.Network != "" && m.RawEvent.Sender != ""
	nonceValid := m.NewRelayerNonce == m.CurrentRelayerNonce+1

	newLen := len(m.NewRelayers)
	newValid := len(m.NewRelayers) == newLen && len(m.NewPowers) == newLen && len(m.Vs) == newLen && len(m.Rs) == newLen && len(m.Ss) == newLen
	currentValid := len(m.CurrentRelayers) == len(m.CurrentPowers)

	return dataValid && nonceValid && newValid && currentValid
}

type RelayerSetUpdateClaimMsg struct {
	BaseMsg BaseMessage

	ChainName       string   `json:"chain_name"`
	EventNonce      uint64   `json:"event_nonce"`
	RelayerSetNonce uint64   `json:"relayer_set_nonce"`
	Members         []string `json:"members"`
	RelayerAddress  string   `json:"relayer_address"`
}

func (m RelayerSetUpdateClaimMsg) GetNonce() (NonceType, uint64) {
	return EventNonceType, m.EventNonce
}

func (m RelayerSetUpdateClaimMsg) Verify() bool {
	baseValid := m.ChainName != "" && m.EventNonce != 0 && m.RelayerSetNonce != 0
	dataValid := len(m.Members) > 0 && m.RelayerAddress != ""

	return baseValid && dataValid
}

// AddBridgeTokenMsg 代表添加代币消息
type AddBridgeTokenMsg struct {
	BaseMsg BaseMessage

	Network       string `json:"network"`
	BlockHeight   uint64 `json:"block_height"`
	TokenContract string `json:"token_contract"` // token合约名字
	EventNonce    uint64 `json:"event_nonce"`

	Name     string `json:"name"`
	Symbol   string `json:"symbol"`
	Decimals uint64 `json:"decimals"`
}

func (m AddBridgeTokenMsg) GetNonce() (NonceType, uint64) {
	return EventNonceType, m.EventNonce
}

func (m AddBridgeTokenMsg) Verify() bool {
	baseValid := m.Network != "" && m.BlockHeight != 0 && m.TokenContract != ""
	tokenValid := m.Name != "" && m.Symbol != "" && m.Decimals > 0

	return baseValid && tokenValid
}

// SendToMeMsg 代表跨入消息
type SendToMeMsg struct {
	BaseMsg BaseMessage

	Network       string `json:"network"`
	TokenContract string `json:"token_contract"` // token合约名字
	BlockHeight   uint64 `json:"block_height"`
	EventNonce    uint64 `json:"event_nonce"`

	Sender   string `json:"sender"`
	Receiver string `json:"receiver"`
	Amount   string `json:"amount"`
}

func (m SendToMeMsg) GetNonce() (NonceType, uint64) {
	return EventNonceType, m.EventNonce
}

func (m SendToMeMsg) Verify() bool {
	baseValid := m.Network != "" && m.TokenContract != "" && m.BlockHeight != 0
	dataValid := m.Sender != "" && m.Receiver != "" && m.Amount != ""

	return baseValid && dataValid
}

// CreateBatchMsg 代表创建批次消息
type CreateBatchMsg struct {
	BaseMsg BaseMessage

	Network       string `json:"network"`
	TokenContract string `json:"token_contract"`
}

func (m CreateBatchMsg) GetNonce() (NonceType, uint64) {
	return BatchNonceType, 0
}

func (m CreateBatchMsg) Verify() bool {
	return m.Network != "" && m.TokenContract != ""
}

// BatchConfirmMsg 代表批量确认消息
type BatchConfirmMsg struct {
	BaseMsg BaseMessage

	Network       string `json:"network"`     // TODO: 事件中添加 network 字段
	TokenContract string `json:"token"`       // TODO: 事件中添加 token 字段
	RelayNonce    uint64 `json:"relay_nonce"` // TODO: 事件中添加 relay_nonce 字段(避免同一区块中存在更新relaySet交易，导致查询的relayNonce不正确)
	BatchNonce    uint64 `json:"nonce"`
	TxIds         string `json:"tx_ids"`
	BatchTimeout  uint64 `json:"timeout"`
}

func (m BatchConfirmMsg) GetNonce() (NonceType, uint64) {
	return BatchNonceType, m.BatchNonce
}

func (m BatchConfirmMsg) Verify() bool {
	return m.Network != "" && m.TokenContract != "" && m.TxIds != "" && m.BatchTimeout > 0
}

// OutgoingBatchMsg 代表批量跨出消息
type OutgoingBatchMsg struct {
	BaseMsg  BaseMessage
	RawEvent *OutgoingBatchConfirmEvent `json:"raw_data"`

	// 交易参数
	CompositeNonce [2]uint64 `json:"composite_nonce"` // nonce[0]：代表中继器状态；nonce[1]：实际消息nonce
	BatchTimeout   uint64    `json:"batch_timeout"`   // TODO:处理批次超时

	Relayers []string   `json:"relayers"`
	Powers   []uint64   `json:"powers"` // TODO: 查询签名中返回powers
	Vs       []uint8    `json:"v"`
	Rs       [][32]byte `json:"r"`
	Ss       [][32]byte `json:"s"`

	Amounts   []uint64 `json:"amounts"` // TODO: 为什么使用UINT64？
	Receivers []string `json:"receivers"`
	Fees      []uint64 `json:"fees"`
}

func (m OutgoingBatchMsg) GetNonce() (NonceType, uint64) {
	return BatchNonceType, m.RawEvent.BatchNonce
}

func (m OutgoingBatchMsg) Verify() bool {
	dataValid := m.RawEvent != nil && m.RawEvent.Network != "" && m.RawEvent.TokenContract != "" && m.RawEvent.Sender != ""
	baseValid := m.BatchTimeout > 0 && len(m.CompositeNonce) == 2

	relayLen := len(m.Relayers)
	relayersValid := relayLen != 0 && len(m.Powers) == relayLen && len(m.Vs) == relayLen && len(m.Rs) == relayLen && len(m.Ss) == relayLen

	txLen := len(m.Amounts)
	amountsValid := txLen != 0 && len(m.Receivers) == txLen && len(m.Fees) == txLen

	return dataValid && baseValid && relayersValid && amountsValid
}

// OutgoingBatchClaimMsg 代表批量跨出确认消息
type OutgoingBatchClaimMsg struct {
	BaseMsg BaseMessage

	ChainName      string `json:"chain_name"`
	BlockHeight    uint64 `json:"block_height"`
	TokenContract  string `json:"token_contract"`
	EventNonce     uint64 `json:"event_nonce"`
	BatchNonce     uint64 `json:"batch_nonce"`
	RelayerAddress string `json:"relayer_address"`
}

func (m OutgoingBatchClaimMsg) GetNonce() (NonceType, uint64) {
	return EventNonceType, m.EventNonce
}

func (m OutgoingBatchClaimMsg) Verify() bool {
	baseValid := m.ChainName != "" && m.BlockHeight != 0 && m.TokenContract != ""
	dataValid := m.EventNonce != 0 && m.BatchNonce != 0 && m.RelayerAddress != ""

	return baseValid && dataValid
}
