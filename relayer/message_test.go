package relayer

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRelaySetConfirmMsg_GetNonce 测试 RelaySetConfirmMsg 的 GetNonce 方法
func TestRelaySetConfirmMsg_GetNonce(t *testing.T) {
	msg := RelaySetConfirmMsg{
		RelayerNonce: 100,
	}

	nonceType, nonce := msg.GetNonce()
	assert.Equal(t, RelayerNonceType, nonceType)
	assert.Equal(t, uint64(100), nonce)
}

// TestRelaySetConfirmMsg_Verify 测试 RelaySetConfirmMsg 的 Verify 方法
func TestRelaySetConfirmMsg_Verify(t *testing.T) {
	tests := []struct {
		name string
		msg  RelaySetConfirmMsg
		want bool
	}{
		{
			name: "valid message",
			msg: RelaySetConfirmMsg{
				Network: "ethereum",
				Len:     5,
			},
			want: true,
		},
		{
			name: "empty network",
			msg: RelaySetConfirmMsg{
				Network: "",
				Len:     5,
			},
			want: false,
		},
		{
			name: "zero length",
			msg: RelaySetConfirmMsg{
				Network: "ethereum",
				Len:     0,
			},
			want: false,
		},
		{
			name: "empty network and zero length",
			msg: RelaySetConfirmMsg{
				Network: "",
				Len:     0,
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.msg.Verify()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestRelaySetUpdateMsg_GetNonce 测试 RelaySetUpdateMsg 的 GetNonce 方法
func TestRelaySetUpdateMsg_GetNonce(t *testing.T) {
	msg := RelaySetUpdateMsg{
		NewRelayerNonce: 50,
	}

	nonceType, nonce := msg.GetNonce()
	assert.Equal(t, RelayerNonceType, nonceType)
	assert.Equal(t, uint64(0), nonce)
}

// TestRelaySetUpdateMsg_Verify 测试 RelaySetUpdateMsg 的 Verify 方法
func TestRelaySetUpdateMsg_Verify(t *testing.T) {
	tests := []struct {
		name string
		msg  RelaySetUpdateMsg
		want bool
	}{
		{
			name: "valid message",
			msg: RelaySetUpdateMsg{
				RawEvent: &RelaySetConfirmEvent{
					Network: "ethereum",
					Sender:  "0x123",
				},
				CurrentRelayerNonce: 10,
				NewRelayerNonce:     11,
				CurrentRelayers:     []string{"0x1", "0x2"},
				CurrentPowers:       []uint64{100, 200},
				NewRelayers:         []string{"0xa", "0xb", "0xc"},
				NewPowers:           []uint64{150, 250, 350},
				Vs:                  []uint8{27, 28, 27},
				Rs:                  [][32]byte{{1}, {2}, {3}},
				Ss:                  [][32]byte{{4}, {5}, {6}},
			},
			want: true,
		},
		{
			name: "nil raw event",
			msg: RelaySetUpdateMsg{
				RawEvent:            nil,
				CurrentRelayerNonce: 10,
				NewRelayerNonce:     11,
			},
			want: false,
		},
		{
			name: "valid nonce increment",
			msg: RelaySetUpdateMsg{
				RawEvent: &RelaySetConfirmEvent{
					Network: "ethereum",
					Sender:  "0x123",
				},
				CurrentRelayerNonce: 10,
				NewRelayerNonce:     12,
				NewRelayers:         []string{"0xa"},
				NewPowers:           []uint64{150},
				Vs:                  []uint8{27},
				Rs:                  [][32]byte{{1}},
				Ss:                  [][32]byte{{4}},
			},
			want: true,
		},
		{
			name: "invalid nonce increment",
			msg: RelaySetUpdateMsg{
				RawEvent: &RelaySetConfirmEvent{
					Network: "ethereum",
					Sender:  "0x123",
				},
				CurrentRelayerNonce: 10,
				NewRelayerNonce:     10,
				NewRelayers:         []string{"0xa"},
				NewPowers:           []uint64{150},
				Vs:                  []uint8{27},
				Rs:                  [][32]byte{{1}},
				Ss:                  [][32]byte{{4}},
			},
			want: false,
		},
		{
			name: "mismatched new arrays length",
			msg: RelaySetUpdateMsg{
				RawEvent: &RelaySetConfirmEvent{
					Network: "ethereum",
					Sender:  "0x123",
				},
				CurrentRelayerNonce: 10,
				NewRelayerNonce:     11,
				NewRelayers:         []string{"0xa", "0xb"},
				NewPowers:           []uint64{150},
				Vs:                  []uint8{27, 28},
				Rs:                  [][32]byte{{1}, {2}},
				Ss:                  [][32]byte{{4}, {5}},
			},
			want: false,
		},
		{
			name: "mismatched current arrays length",
			msg: RelaySetUpdateMsg{
				RawEvent: &RelaySetConfirmEvent{
					Network: "ethereum",
					Sender:  "0x123",
				},
				CurrentRelayerNonce: 10,
				NewRelayerNonce:     11,
				CurrentRelayers:     []string{"0x1", "0x2"},
				CurrentPowers:       []uint64{100},
				NewRelayers:         []string{"0xa"},
				NewPowers:           []uint64{150},
				Vs:                  []uint8{27},
				Rs:                  [][32]byte{{1}},
				Ss:                  [][32]byte{{4}},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.msg.Verify()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestAddBridgeTokenMsg_GetNonce 测试 AddBridgeTokenMsg 的 GetNonce 方法
func TestAddBridgeTokenMsg_GetNonce(t *testing.T) {
	msg := AddBridgeTokenMsg{
		EventNonce: 42,
	}

	nonceType, nonce := msg.GetNonce()
	assert.Equal(t, EventNonceType, nonceType)
	assert.Equal(t, uint64(42), nonce)
}

// TestAddBridgeTokenMsg_Verify 测试 AddBridgeTokenMsg 的 Verify 方法
func TestAddBridgeTokenMsg_Verify(t *testing.T) {
	tests := []struct {
		name string
		msg  AddBridgeTokenMsg
		want bool
	}{
		{
			name: "valid message",
			msg: AddBridgeTokenMsg{
				Network:       "ethereum",
				BlockHeight:   1000,
				TokenContract: "0xToken",
				Name:          "TestToken",
				Symbol:        "TT",
				Decimals:      18,
			},
			want: true,
		},
		{
			name: "empty network",
			msg: AddBridgeTokenMsg{
				Network:       "",
				BlockHeight:   1000,
				TokenContract: "0xToken",
				Name:          "TestToken",
				Symbol:        "TT",
				Decimals:      18,
			},
			want: false,
		},
		{
			name: "zero block height",
			msg: AddBridgeTokenMsg{
				Network:       "ethereum",
				BlockHeight:   0,
				TokenContract: "0xToken",
				Name:          "TestToken",
				Symbol:        "TT",
				Decimals:      18,
			},
			want: false,
		},
		{
			name: "empty token contract",
			msg: AddBridgeTokenMsg{
				Network:       "ethereum",
				BlockHeight:   1000,
				TokenContract: "",
				Name:          "TestToken",
				Symbol:        "TT",
				Decimals:      18,
			},
			want: false,
		},
		{
			name: "empty name",
			msg: AddBridgeTokenMsg{
				Network:       "ethereum",
				BlockHeight:   1000,
				TokenContract: "0xToken",
				Name:          "",
				Symbol:        "TT",
				Decimals:      18,
			},
			want: false,
		},
		{
			name: "empty symbol",
			msg: AddBridgeTokenMsg{
				Network:       "ethereum",
				BlockHeight:   1000,
				TokenContract: "0xToken",
				Name:          "TestToken",
				Symbol:        "",
				Decimals:      18,
			},
			want: false,
		},
		{
			name: "zero decimals",
			msg: AddBridgeTokenMsg{
				Network:       "ethereum",
				BlockHeight:   1000,
				TokenContract: "0xToken",
				Name:          "TestToken",
				Symbol:        "TT",
				Decimals:      0,
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.msg.Verify()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestSendToMeMsg_GetNonce 测试 SendToMeMsg 的 GetNonce 方法
func TestSendToMeMsg_GetNonce(t *testing.T) {
	msg := SendToMeMsg{
		EventNonce: 123,
	}

	nonceType, nonce := msg.GetNonce()
	assert.Equal(t, EventNonceType, nonceType)
	assert.Equal(t, uint64(123), nonce)
}

// TestSendToMeMsg_Verify 测试 SendToMeMsg 的 Verify 方法
func TestSendToMeMsg_Verify(t *testing.T) {
	tests := []struct {
		name string
		msg  SendToMeMsg
		want bool
	}{
		{
			name: "valid message",
			msg: SendToMeMsg{
				Network:       "ethereum",
				TokenContract: "0xToken",
				BlockHeight:   1000,
				Sender:        "0xSender",
				Receiver:      "0xReceiver",
				Amount:        "1000000",
			},
			want: true,
		},
		{
			name: "empty network",
			msg: SendToMeMsg{
				Network:       "",
				TokenContract: "0xToken",
				BlockHeight:   1000,
				Sender:        "0xSender",
				Receiver:      "0xReceiver",
				Amount:        "1000000",
			},
			want: false,
		},
		{
			name: "empty token contract",
			msg: SendToMeMsg{
				Network:       "ethereum",
				TokenContract: "",
				BlockHeight:   1000,
				Sender:        "0xSender",
				Receiver:      "0xReceiver",
				Amount:        "1000000",
			},
			want: false,
		},
		{
			name: "zero block height",
			msg: SendToMeMsg{
				Network:       "ethereum",
				TokenContract: "0xToken",
				BlockHeight:   0,
				Sender:        "0xSender",
				Receiver:      "0xReceiver",
				Amount:        "1000000",
			},
			want: false,
		},
		{
			name: "empty sender",
			msg: SendToMeMsg{
				Network:       "ethereum",
				TokenContract: "0xToken",
				BlockHeight:   1000,
				Sender:        "",
				Receiver:      "0xReceiver",
				Amount:        "1000000",
			},
			want: false,
		},
		{
			name: "empty receiver",
			msg: SendToMeMsg{
				Network:       "ethereum",
				TokenContract: "0xToken",
				BlockHeight:   1000,
				Sender:        "0xSender",
				Receiver:      "",
				Amount:        "1000000",
			},
			want: false,
		},
		{
			name: "empty amount",
			msg: SendToMeMsg{
				Network:       "ethereum",
				TokenContract: "0xToken",
				BlockHeight:   1000,
				Sender:        "0xSender",
				Receiver:      "0xReceiver",
				Amount:        "",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.msg.Verify()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestCreateBatchMsg_GetNonce 测试 CreateBatchMsg 的 GetNonce 方法
func TestCreateBatchMsg_GetNonce(t *testing.T) {
	msg := CreateBatchMsg{}

	nonceType, nonce := msg.GetNonce()
	assert.Equal(t, BatchNonceType, nonceType)
	assert.Equal(t, uint64(0), nonce)
}

// TestCreateBatchMsg_Verify 测试 CreateBatchMsg 的 Verify 方法
func TestCreateBatchMsg_Verify(t *testing.T) {
	tests := []struct {
		name string
		msg  CreateBatchMsg
		want bool
	}{
		{
			name: "valid message",
			msg: CreateBatchMsg{
				Network: "ethereum",
				Token:   "0xToken",
			},
			want: true,
		},
		{
			name: "empty network",
			msg: CreateBatchMsg{
				Network: "",
				Token:   "0xToken",
			},
			want: false,
		},
		{
			name: "empty token contract",
			msg: CreateBatchMsg{
				Network: "ethereum",
				Token:   "",
			},
			want: false,
		},
		{
			name: "both empty",
			msg: CreateBatchMsg{
				Network: "",
				Token:   "",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.msg.Verify()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestOutgoingBatchConfirmMsg_GetNonce 测试 OutgoingBatchConfirmMsg 的 GetNonce 方法
func TestOutgoingBatchConfirmMsg_GetNonce(t *testing.T) {
	msg := BatchConfirmMsg{
		BatchNonce: 99,
	}

	nonceType, nonce := msg.GetNonce()
	assert.Equal(t, BatchNonceType, nonceType)
	assert.Equal(t, uint64(99), nonce)
}

// TestOutgoingBatchConfirmMsg_Verify 测试 OutgoingBatchConfirmMsg 的 Verify 方法
func TestOutgoingBatchConfirmMsg_Verify(t *testing.T) {
	tests := []struct {
		name string
		msg  BatchConfirmMsg
		want bool
	}{
		{
			name: "valid message",
			msg: BatchConfirmMsg{
				Network:       "ethereum",
				TokenContract: "0xToken",
				TxIds:         "1,2,3",
				BatchTimeout:  1000,
			},
			want: true,
		},
		{
			name: "empty network",
			msg: BatchConfirmMsg{
				Network:       "",
				TokenContract: "0xToken",
				TxIds:         "1,2,3",
				BatchTimeout:  1000,
			},
			want: false,
		},
		{
			name: "empty token contract",
			msg: BatchConfirmMsg{
				Network:       "ethereum",
				TokenContract: "",
				TxIds:         "1,2,3",
				BatchTimeout:  1000,
			},
			want: false,
		},
		{
			name: "empty tx ids",
			msg: BatchConfirmMsg{
				Network:       "ethereum",
				TokenContract: "0xToken",
				TxIds:         "",
				BatchTimeout:  1000,
			},
			want: false,
		},
		{
			name: "zero batch timeout",
			msg: BatchConfirmMsg{
				Network:       "ethereum",
				TokenContract: "0xToken",
				TxIds:         "1,2,3",
				BatchTimeout:  0,
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.msg.Verify()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestOutgoingBatchMsg_GetNonce 测试 OutgoingBatchMsg 的 GetNonce 方法
func TestOutgoingBatchMsg_GetNonce(t *testing.T) {
	msg := OutgoingBatchMsg{
		RawEvent: &OutgoingBatchConfirmEvent{
			BatchNonce: 77,
		},
	}

	nonceType, nonce := msg.GetNonce()
	assert.Equal(t, BatchNonceType, nonceType)
	assert.Equal(t, uint64(77), nonce)
}

// TestOutgoingBatchMsg_Verify 测试 OutgoingBatchMsg 的 Verify 方法
func TestOutgoingBatchMsg_Verify(t *testing.T) {
	tests := []struct {
		name string
		msg  OutgoingBatchMsg
		want bool
	}{
		{
			name: "valid message",
			msg: OutgoingBatchMsg{
				RawEvent: &OutgoingBatchConfirmEvent{
					Network:       "ethereum",
					TokenContract: "0xToken",
					Sender:        "0xSender",
				},
				CompositeNonce: [2]uint64{1, 2},
				BatchTimeout:   1000,
				Relayers:       []string{"0x1", "0x2"},
				Powers:         []uint64{100, 200},
				Vs:             []uint8{27, 28},
				Rs:             [][32]byte{{1}, {2}},
				Ss:             [][32]byte{{3}, {4}},
				Amounts:        []string{"1000", "2000"},
				Receivers:      []string{"0xa", "0xb"},
				Fees:           []string{"10", "20"},
			},
			want: true,
		},
		{
			name: "nil raw event",
			msg: OutgoingBatchMsg{
				RawEvent:       nil,
				CompositeNonce: [2]uint64{1, 2},
				BatchTimeout:   1000,
			},
			want: false,
		},
		{
			name: "zero batch timeout",
			msg: OutgoingBatchMsg{
				RawEvent: &OutgoingBatchConfirmEvent{
					Network:       "ethereum",
					TokenContract: "0xToken",
					Sender:        "0xSender",
				},
				CompositeNonce: [2]uint64{1, 2},
				BatchTimeout:   0,
			},
			want: false,
		},
		{
			name: "invalid composite nonce length",
			msg: OutgoingBatchMsg{
				RawEvent: &OutgoingBatchConfirmEvent{
					Network:       "ethereum",
					TokenContract: "0xToken",
					Sender:        "0xSender",
				},
				CompositeNonce: [2]uint64{},
				BatchTimeout:   1000,
			},
			want: false,
		},
		{
			name: "mismatched relayers arrays",
			msg: OutgoingBatchMsg{
				RawEvent: &OutgoingBatchConfirmEvent{
					Network:       "ethereum",
					TokenContract: "0xToken",
					Sender:        "0xSender",
				},
				CompositeNonce: [2]uint64{1, 2},
				BatchTimeout:   1000,
				Relayers:       []string{"0x1", "0x2"},
				Powers:         []uint64{100},
				Vs:             []uint8{27, 28},
				Rs:             [][32]byte{{1}, {2}},
				Ss:             [][32]byte{{3}, {4}},
			},
			want: false,
		},
		{
			name: "empty relayers",
			msg: OutgoingBatchMsg{
				RawEvent: &OutgoingBatchConfirmEvent{
					Network:       "ethereum",
					TokenContract: "0xToken",
					Sender:        "0xSender",
				},
				CompositeNonce: [2]uint64{1, 2},
				BatchTimeout:   1000,
				Relayers:       []string{},
				Powers:         []uint64{},
				Vs:             []uint8{},
				Rs:             [][32]byte{},
				Ss:             [][32]byte{},
			},
			want: false,
		},
		{
			name: "mismatched amounts arrays",
			msg: OutgoingBatchMsg{
				RawEvent: &OutgoingBatchConfirmEvent{
					Network:       "ethereum",
					TokenContract: "0xToken",
					Sender:        "0xSender",
				},
				CompositeNonce: [2]uint64{1, 2},
				BatchTimeout:   1000,
				Relayers:       []string{"0x1"},
				Powers:         []uint64{100},
				Vs:             []uint8{27},
				Rs:             [][32]byte{{1}},
				Ss:             [][32]byte{{3}},
				Amounts:        []string{"1000", "2000"},
				Receivers:      []string{"0xa"},
				Fees:           []string{"10", "20"},
			},
			want: false,
		},
		{
			name: "empty amounts",
			msg: OutgoingBatchMsg{
				RawEvent: &OutgoingBatchConfirmEvent{
					Network:       "ethereum",
					TokenContract: "0xToken",
					Sender:        "0xSender",
				},
				CompositeNonce: [2]uint64{1, 2},
				BatchTimeout:   1000,
				Relayers:       []string{"0x1"},
				Powers:         []uint64{100},
				Vs:             []uint8{27},
				Rs:             [][32]byte{{1}},
				Ss:             [][32]byte{{3}},
				Amounts:        []string{},
				Receivers:      []string{},
				Fees:           []string{},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.msg.Verify()
			assert.Equal(t, tt.want, got)
		})
	}
}
