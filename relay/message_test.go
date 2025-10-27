package relay

import (
	"math/big"
	"testing"
)

// 测试所有消息类型是否实现了 Message 接口
func TestMessageInterface(t *testing.T) {
	// 使用编译时检查
	var _ Message = SendInMsg{}
	var _ Message = AddTokenMsg{}
	var _ Message = CreateBatchMsg{}
	var _ Message = BatchOutMsg{}
}

// 测试通过 Message 接口使用 channel
func TestMessageChannel(t *testing.T) {
	msgChan := make(chan Message, 10)

	// 创建不同类型的消息
	sendMsg := SendInMsg{
		TokenContract: "0x123",
		Sender:        "0xabc",
		Receiver:      "0xdef",
		Amount:        "1000",
		EventNonce:    big.NewInt(1),
	}

	addTokenMsg := AddTokenMsg{
		TokenContract: "0x456",
		Name:          "Test Token",
		Symbol:        "TST",
		Decimals:      18,
		EventNonce:    big.NewInt(2),
	}

	perOutMsg := CreateBatchMsg{
		BatchNonce: big.NewInt(3),
		TxHash:     "0x789",
		Sender:     "0xghi",
		Receiver:   "0xjkl",
		Amount:     "2000",
	}

	batchMsg := BatchOutMsg{
		CompositeNonce: [2]*big.Int{big.NewInt(0), big.NewInt(4)},
		Token:          "0xmno",
		FeeReceiver:    "0xpqr",
	}

	// 发送不同类型的消息到同一个 channel
	msgChan <- sendMsg
	msgChan <- addTokenMsg
	msgChan <- perOutMsg
	msgChan <- batchMsg

	// 从 channel 接收并验证
	for i := 0; i < 4; i++ {
		msg := <-msgChan
		nonce := msg.GetNonce()

		expectedNonce := big.NewInt(int64(i + 1))
		if nonce.Cmp(expectedNonce) != 0 {
			t.Errorf("Expected nonce %v, got %v", expectedNonce, nonce)
		}

		// 类型断言测试
		switch v := msg.(type) {
		case SendInMsg:
			t.Logf("Received SendInMsg with nonce %v", v.GetNonce())
		case AddTokenMsg:
			t.Logf("Received AddTokenMsg with nonce %v", v.GetNonce())
		case CreateBatchMsg:
			t.Logf("Received PerOutMsg with nonce %v", v.GetNonce())
		case BatchOutMsg:
			t.Logf("Received BatchOutMsg with nonce %v", v.GetNonce())
		default:
			t.Errorf("Unknown message type: %T", v)
		}
	}
}

// 测试处理混合消息的函数
func TestProcessMessages(t *testing.T) {
	messages := []Message{
		SendInMsg{EventNonce: big.NewInt(1)},
		AddTokenMsg{EventNonce: big.NewInt(2)},
		CreateBatchMsg{BatchNonce: big.NewInt(3)},
		BatchOutMsg{CompositeNonce: [2]*big.Int{big.NewInt(0), big.NewInt(4)}},
	}

	for i, msg := range messages {
		expectedNonce := big.NewInt(int64(i + 1))
		if msg.GetNonce().Cmp(expectedNonce) != 0 {
			t.Errorf("Message %d: expected nonce %v, got %v", i, expectedNonce, msg.GetNonce())
		}
	}
}
