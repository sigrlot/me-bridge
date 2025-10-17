package relay

import "math/big"

// Message 通用消息接口
type Message interface {
	GetNonce() *big.Int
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

// SendInMsg 代表从源端接收到的跨入消息
type SendInMsg struct {
	TokenContract string   `json:"token"`
	Sender        string   `json:"sender"`
	Receiver      string   `json:"receiver"`
	Amount        string   `json:"amount"`
	EventNonce    *big.Int `json:"nonce"`
}

func (m SendInMsg) GetNonce() *big.Int {
	return m.EventNonce
}

// PerOutMsg 代表从目标端发送的跨出消息
type PerOutMsg struct {
	EventNonce *big.Int `json:"nonce"`
	TxHash     string   `json:"hash"`
	Sender     string   `json:"sender"`
	Receiver   string   `json:"receiver"`
	Amount     string   `json:"amount"`
}

func (m PerOutMsg) GetNonce() *big.Int {
	return m.EventNonce
}

// BatchOutMsg 代表从目标端发送的预签名批量消息
type BatchOutMsg struct {
	// Nonces uint64 `json:"nonces"`
	// Data   []byte `json:"data"`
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
	return m.CompositeNonce[1]
}
