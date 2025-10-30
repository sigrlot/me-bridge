package relayer

// Message 通用消息接口
type Message interface {
	// GetNonce 返回消息的nonce
	GetNonce() uint64

	// Verify 验证消息内容是否合法
	Verify(nonce uint64) bool
}

// RelaySetConfirmMsg 代表中继器集合更新的确认消息
type RelaySetConfirmMsg struct {
	ChainName    string `json:"chain_name"`
	RelayerNonce uint64 `json:"relayer_nonce"`
	Len          uint64 `json:"len"`
}

func (m RelaySetConfirmMsg) GetNonce() uint64 {
	return m.RelayerNonce
}

func (m RelaySetConfirmMsg) Verify(nonce uint64) bool {
	return m.ChainName != "" && m.RelayerNonce == nonce && m.Len > 0
}

// RelaySetUpdateMsg 代表中继器集合更新消息
type RelaySetUpdateMsg struct {
	RawData *RelaySetConfirmEvent `json:"raw_data"`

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

type RelaySetConfirmEvent struct {
	ChainName string `json:"chain_name"`
	// RelayerNonce uint64 `json:"relayer_nonce"`
	Sender string `json:"sender"`
}

func (m RelaySetUpdateMsg) GetNonce() uint64 {
	return m.RawData.RelayerNonce
}

func (m RelaySetUpdateMsg) Verify(nonce uint64) bool {
	dataValid := m.RawData != nil && m.RawData.ChainName != "" && m.RawData.RelayerNonce == nonce && m.RawData.Sender != ""
	nonceValid := m.NewRelayerNonce == nonce && m.CurrentRelayerNonce == nonce-1

	newLen := len(m.NewRelayers)
	newValid := len(m.NewRelayers) == newLen && len(m.NewPowers) == newLen && len(m.Vs) == newLen && len(m.Rs) == newLen && len(m.Ss) == newLen
	currentValid := len(m.CurrentRelayers) == len(m.CurrentPowers)

	return dataValid && nonceValid && newValid && currentValid
}

// AddBridgeTokenMsg 代表添加代币消息
type AddBridgeTokenMsg struct {
	ChainName     string `json:"chain_name"`
	BlockHeight   uint64 `json:"block_height"`
	TokenContract string `json:"token_contract"` // token合约名字
	EventNonce    uint64 `json:"event_nonce"`

	Name     string `json:"name"`
	Symbol   string `json:"symbol"`
	Decimals uint64 `json:"decimals"`
}

func (m AddBridgeTokenMsg) GetNonce() uint64 {
	return m.EventNonce
}

func (m AddBridgeTokenMsg) Verify(nonce uint64) bool {
	baseValid := m.ChainName != "" && m.BlockHeight != 0 && m.TokenContract != "" && m.EventNonce == nonce
	tokenValid := m.Name != "" && m.Symbol != "" && m.Decimals > 0

	return baseValid && tokenValid
}

// SendToMeMsg 代表跨入消息
type SendToMeMsg struct {
	ChainName     string `json:"chain_name"`
	TokenContract string `json:"token_contract"` // token合约名字
	BlockHeight   uint64 `json:"block_height"`
	EventNonce    uint64 `json:"event_nonce"`

	Sender   string `json:"sender"`
	Receiver string `json:"receiver"`
	Amount   string `json:"amount"`
}

func (m SendToMeMsg) GetNonce() uint64 {
	return m.EventNonce
}

func (m SendToMeMsg) Verify(nonce uint64) bool {
	baseValid := m.ChainName != "" && m.TokenContract != "" && m.BlockHeight != 0 && m.EventNonce == nonce
	dataValid := m.Sender != "" && m.Receiver != "" && m.Amount != ""

	return baseValid && dataValid
}

// CreateBatchMsg 代表创建批次消息
type CreateBatchMsg struct {
	ChainName     string `json:"chain_name"`
	TokenContract string `json:"token_contract"`
}

func (m CreateBatchMsg) GetNonce() uint64 {
	return 0
}

func (m CreateBatchMsg) Verify(nonce uint64) bool {
	return m.ChainName != "" && m.TokenContract != ""
}

// OutgoingBatchConfirmMsg 代表批量跨出的确认消息
type OutgoingBatchConfirmMsg struct {
	ChainName     string `json:"chain_name"`  // TODO: 事件中添加 chain_name 字段
	TokenContract string `json:"token"`       // TODO: 事件中添加 token 字段
	RelayNonce    uint64 `json:"relay_nonce"` // TODO: 事件中添加 relay_nonce 字段(避免同一区块中存在更新relaySet交易，导致查询的relayNonce不正确)
	BatchNonce    uint64 `json:"nonce"`
	TxIds         string `json:"tx_ids"`
	BatchTimeout  uint64 `json:"timeout"`
}

func (m OutgoingBatchConfirmMsg) GetNonce() uint64 {
	return m.BatchNonce
}

func (m OutgoingBatchConfirmMsg) Verify(nonce uint64) bool {
	return m.ChainName != "" && m.TokenContract != "" && m.BatchNonce == nonce && m.TxIds != "" && m.BatchTimeout > 0
}

// OutgoingBatchMsg 代表批量跨出消息
type OutgoingBatchMsg struct {
	RawData *OutgoingBatchConfirmEvent `json:"raw_data"`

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

type OutgoingBatchConfirmEvent struct {
	ChainName     string `json:"chain_name"`
	TokenContract string `json:"token_contract"`
	BatchNonce    uint64 `json:"batch_nonce"`
	Sender        string `json:"sender"`
}

func (m OutgoingBatchMsg) GetNonce() uint64 {
	return m.RawData.BatchNonce
}

func (m OutgoingBatchMsg) Verify(nonce uint64) bool {
	dataValid := m.RawData != nil && m.RawData.ChainName != "" && m.RawData.TokenContract != "" && m.RawData.BatchNonce == nonce && m.RawData.Sender != ""
	baseValid := m.BatchTimeout > 0 && len(m.CompositeNonce) == 2 && m.CompositeNonce[1] == nonce // 使用 CompositeNonce[1] 作为消息 nonce

	relayLen := len(m.Relayers)
	relayersValid := relayLen != 0 && len(m.Powers) == relayLen && len(m.Vs) == relayLen && len(m.Rs) == relayLen && len(m.Ss) == relayLen

	txLen := len(m.Amounts)
	amountsValid := txLen != 0 && len(m.Receivers) == txLen && len(m.Fees) == txLen

	return dataValid && baseValid && relayersValid && amountsValid
}
