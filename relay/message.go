package relay

import "math/big"

// Message 通用消息接口
type Message interface {
	// GetNonce 返回消息的 nonce
	GetNonce() *big.Int

	// ValidateNonce 验证消息的 nonce 是否符合预期
	ValidateNonce(expectedNonce *big.Int) bool
}

// UpdateRelaySetMsg 代表更新中继器的消息
type UpdateRelaySetMsg struct {
	RelayNonce uint64 `json:"relay_nonce"`
	Len        uint8  `json:"len"`
}

func (m UpdateRelaySetMsg) GetNonce() *big.Int {
	return new(big.Int).SetUint64(m.RelayNonce)
}

func (m UpdateRelaySetMsg) ValidateNonce(expectedNonce *big.Int) bool {
	return m.GetNonce().Cmp(expectedNonce) == 0
}

// AddTokenMsg 代表从源端接收到的添加代币消息
type AddTokenMsg struct {
	TokenContract string   `json:"token"`
	Name          string   `json:"name"`
	Symbol        string   `json:"symbol"`
	Decimals      uint8    `json:"decimals"`
	EventNonce    *big.Int `json:"event_nonce"`
}

func (m AddTokenMsg) GetNonce() *big.Int {
	return m.EventNonce
}

func (m AddTokenMsg) ValidateNonce(expectedNonce *big.Int) bool {
	return m.EventNonce.Cmp(expectedNonce) == 0
}

// SendInMsg 代表从源端接收到的跨入消息
type SendInMsg struct {
	TokenContract string   `json:"token"`
	BlockHeight   uint64   `json:"block_height"`
	Sender        string   `json:"sender"`
	Receiver      string   `json:"receiver"`
	Amount        string   `json:"amount"`
	EventNonce    uint64 `json:"nonce"`
}

func (m SendInMsg) GetNonce() *big.Int {
	return m.EventNonce
}

func (m SendInMsg) ValidateNonce(expectedNonce *big.Int) bool {
	return m.EventNonce.Cmp(expectedNonce) == 0
}

// CreateBatchMsg 代表从目标端发送的跨出消息
type CreateBatchMsg struct {
	BatchNonce *big.Int `json:"nonce"`
	TxHash     string   `json:"hash"`
	TxIds      string   `json:"tx_ids"`
	Amount     string   `json:"amount"`
	Timeout    uint64   `json:"timeout"`
}

func (m CreateBatchMsg) GetNonce() *big.Int {
	return m.BatchNonce
}

func (m CreateBatchMsg) ValidateNonce(expectedNonce *big.Int) bool {
	return m.BatchNonce.Cmp(expectedNonce) == 0
}

// BatchOutMsg 代表从目标端发送的预签名批量消息
type BatchOutMsg struct {
	Relayers       []string    `json:"relayers"`
	Powers         []*big.Int  `json:"powers"`
	V              []uint8     `json:"v"`
	R              [][32]byte  `json:"r"`
	S              [][32]byte  `json:"s"`
	Amounts        []*big.Int  `json:"amounts"`
	Recivers       []string    `json:"recivers"`
	Fees           []*big.Int  `json:"fees"`
	CompositeNonce [2]*big.Int `json:"composite_nonce"` // nonce[0]：代表中继器状态；nonce[1]：实际消息nonce
	Token          string      `json:"token"`
	BatchTimeout   uint64      `json:"batch_timeout"` // TODO:批次超时？
	FeeReceiver    string      `json:"fee_receiver"`  // 每次跨出都指定手续费接收地址
}

func (m BatchOutMsg) GetNonce() *big.Int {
	// 使用 CompositeNonce[1] 作为消息 nonce
	if len(m.CompositeNonce) > 1 && m.CompositeNonce[1] != nil {
		return m.CompositeNonce[1]
	}
	return big.NewInt(0)
}

func (m BatchOutMsg) ValidateNonce(expectedNonce *big.Int) bool {
	// BatchOutMsg 使用 CompositeNonce[1]
	nonce := m.GetNonce()

	// Endpoint 会负责管理 Listener 和 Executor 的生命周期
	// Relay 只需要清理自己的资源
	if nonce.Cmp(big.NewInt(0)) == 0 {
		// 如果 nonce 为 0，可能是未设置，允许通过
		return true
	}
	return nonce.Cmp(expectedNonce) == 0
}
