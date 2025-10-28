package relayer

import (
	"math/big"
	"testing"
	"time"
)

// testMessage 测试用的简单消息
type testMessage struct {
	nonce *big.Int
	data  string
}

func (m testMessage) GetNonce() *big.Int {
	return m.nonce
}

func (m testMessage) ValidateNonce(expectedNonce *big.Int) bool {
	return m.nonce.Cmp(expectedNonce) == 0
}

func TestQueue_OrderedMessages(t *testing.T) {
	q := NewQueue(nil, 10)
	defer q.Close()

	// 按顺序发送消息
	for i := 1; i <= 5; i++ {
		q.InChan() <- testMessage{
			nonce: big.NewInt(int64(i)),
			data:  "message-" + string(rune(i)),
		}
	}

	// 验证按顺序接收
	for i := 1; i <= 5; i++ {
		select {
		case msg := <-q.OutChan():
			if msg.GetNonce().Cmp(big.NewInt(int64(i))) != 0 {
				t.Errorf("Expected nonce %d, got %d", i, msg.GetNonce().Int64())
			}
		case <-time.After(time.Second):
			t.Fatalf("Timeout waiting for message %d", i)
		}
	}
}

func TestQueue_UnorderedMessages(t *testing.T) {
	q := NewQueue(nil, 10)
	defer q.Close()

	// 乱序发送消息：3, 1, 4, 2, 5
	order := []int64{3, 1, 4, 2, 5}
	for _, n := range order {
		q.InChan() <- testMessage{
			nonce: big.NewInt(n),
			data:  "message",
		}
	}

	// 应该按顺序接收：1, 2, 3, 4, 5
	for i := 1; i <= 5; i++ {
		select {
		case msg := <-q.OutChan():
			if msg.GetNonce().Cmp(big.NewInt(int64(i))) != 0 {
				t.Errorf("Expected nonce %d, got %d", i, msg.GetNonce().Int64())
			}
		case <-time.After(time.Second):
			t.Fatalf("Timeout waiting for message %d", i)
		}
	}
}

func TestQueue_MissingMessage(t *testing.T) {
	q := NewQueue(nil, 10)
	defer q.Close()

	// 发送消息：1, 2, 4, 5（跳过3）
	q.InChan() <- testMessage{nonce: big.NewInt(1), data: "msg1"}
	q.InChan() <- testMessage{nonce: big.NewInt(2), data: "msg2"}
	q.InChan() <- testMessage{nonce: big.NewInt(4), data: "msg4"}
	q.InChan() <- testMessage{nonce: big.NewInt(5), data: "msg5"}

	// 应该只能接收到 1 和 2
	for i := 1; i <= 2; i++ {
		select {
		case msg := <-q.OutChan():
			if msg.GetNonce().Cmp(big.NewInt(int64(i))) != 0 {
				t.Errorf("Expected nonce %d, got %d", i, msg.GetNonce().Int64())
			}
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("Timeout waiting for message %d", i)
		}
	}

	// 验证缓冲区中有 2 个消息（4 和 5）
	if bufferSize := q.GetBufferSize(); bufferSize != 2 {
		t.Errorf("Expected buffer size 2, got %d", bufferSize)
	}

	// 不应该收到消息 4（因为缺少 3）
	select {
	case msg := <-q.OutChan():
		t.Errorf("Unexpected message received: nonce=%d", msg.GetNonce().Int64())
	case <-time.After(100 * time.Millisecond):
		// 正常，没有收到消息
	}

	// 发送缺失的消息 3
	q.InChan() <- testMessage{nonce: big.NewInt(3), data: "msg3"}

	// 现在应该能接收到 3, 4, 5
	for i := 3; i <= 5; i++ {
		select {
		case msg := <-q.OutChan():
			if msg.GetNonce().Cmp(big.NewInt(int64(i))) != 0 {
				t.Errorf("Expected nonce %d, got %d", i, msg.GetNonce().Int64())
			}
		case <-time.After(time.Second):
			t.Fatalf("Timeout waiting for message %d", i)
		}
	}

	// 缓冲区应该为空
	if bufferSize := q.GetBufferSize(); bufferSize != 0 {
		t.Errorf("Expected empty buffer, got size %d", bufferSize)
	}
}

func TestQueue_DuplicateMessages(t *testing.T) {
	q := NewQueue(nil, 10)
	defer q.Close()

	// 发送消息 1, 2, 2（重复）, 3
	q.InChan() <- testMessage{nonce: big.NewInt(1), data: "msg1"}
	q.InChan() <- testMessage{nonce: big.NewInt(2), data: "msg2"}
	q.InChan() <- testMessage{nonce: big.NewInt(2), data: "msg2-duplicate"}
	q.InChan() <- testMessage{nonce: big.NewInt(3), data: "msg3"}

	// 应该只接收到 1, 2, 3（重复的被忽略）
	for i := 1; i <= 3; i++ {
		select {
		case msg := <-q.OutChan():
			if msg.GetNonce().Cmp(big.NewInt(int64(i))) != 0 {
				t.Errorf("Expected nonce %d, got %d", i, msg.GetNonce().Int64())
			}
		case <-time.After(time.Second):
			t.Fatalf("Timeout waiting for message %d", i)
		}
	}

	// 不应该有更多消息
	select {
	case msg := <-q.OutChan():
		t.Errorf("Unexpected extra message: nonce=%d", msg.GetNonce().Int64())
	case <-time.After(100 * time.Millisecond):
		// 正常
	}
}

func TestQueue_WithStartNonce(t *testing.T) {
	startNonce := big.NewInt(100)
	q := NewQueue(startNonce, 10)
	defer q.Close()

	// 验证初始 nonce
	if q.GetNextNonce().Cmp(startNonce) != 0 {
		t.Errorf("Expected start nonce %d, got %d", startNonce.Int64(), q.GetNextNonce().Int64())
	}

	// 发送从 100 开始的消息
	for i := 100; i < 105; i++ {
		q.InChan() <- testMessage{
			nonce: big.NewInt(int64(i)),
			data:  "message",
		}
	}

	// 验证按顺序接收
	for i := 100; i < 105; i++ {
		select {
		case msg := <-q.OutChan():
			if msg.GetNonce().Cmp(big.NewInt(int64(i))) != 0 {
				t.Errorf("Expected nonce %d, got %d", i, msg.GetNonce().Int64())
			}
		case <-time.After(time.Second):
			t.Fatalf("Timeout waiting for message %d", i)
		}
	}
}

func TestQueue_HighVolume(t *testing.T) {
	q := NewQueue(nil, 100)
	defer q.Close()

	count := 1000

	// 并发发送大量乱序消息
	go func() {
		// 先发送偶数
		for i := 2; i <= count; i += 2 {
			q.InChan() <- testMessage{
				nonce: big.NewInt(int64(i)),
				data:  "even",
			}
		}
		// 再发送奇数
		for i := 1; i <= count; i += 2 {
			q.InChan() <- testMessage{
				nonce: big.NewInt(int64(i)),
				data:  "odd",
			}
		}
	}()

	// 验证按顺序接收所有消息
	for i := 1; i <= count; i++ {
		select {
		case msg := <-q.OutChan():
			if msg.GetNonce().Cmp(big.NewInt(int64(i))) != 0 {
				t.Errorf("Expected nonce %d, got %d", i, msg.GetNonce().Int64())
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("Timeout waiting for message %d", i)
		}
	}
}

func TestQueue_RealWorldScenario(t *testing.T) {
	q := NewQueue(nil, 50)
	defer q.Close()

	// 模拟真实场景：消息可能乱序到达，有些延迟
	messages := []struct {
		nonce *big.Int
		delay time.Duration
	}{
		{big.NewInt(1), 0},
		{big.NewInt(3), 10 * time.Millisecond}, // 3 先到
		{big.NewInt(2), 20 * time.Millisecond}, // 2 后到
		{big.NewInt(5), 30 * time.Millisecond}, // 5 先到
		{big.NewInt(4), 40 * time.Millisecond}, // 4 后到
		{big.NewInt(7), 50 * time.Millisecond}, // 7 先到
		{big.NewInt(6), 60 * time.Millisecond}, // 6 后到
		{big.NewInt(8), 70 * time.Millisecond},
	}

	// 发送消息
	go func() {
		for _, m := range messages {
			time.Sleep(m.delay)
			q.InChan() <- testMessage{
				nonce: m.nonce,
				data:  "message",
			}
		}
	}()

	// 应该按顺序接收所有消息
	for i := 1; i <= 8; i++ {
		select {
		case msg := <-q.OutChan():
			if msg.GetNonce().Cmp(big.NewInt(int64(i))) != 0 {
				t.Errorf("Expected nonce %d, got %d", i, msg.GetNonce().Int64())
			}
			t.Logf("✓ Received message with nonce %d", i)
		case <-time.After(2 * time.Second):
			t.Fatalf("Timeout waiting for message %d (buffer size: %d, next nonce: %d)",
				i, q.GetBufferSize(), q.GetNextNonce().Int64())
		}
	}
}

func BenchmarkQueue_Sequential(b *testing.B) {
	q := NewQueue(nil, 1000)
	defer q.Close()

	b.ResetTimer()
	go func() {
		for i := 0; i < b.N; i++ {
			q.InChan() <- testMessage{
				nonce: big.NewInt(int64(i + 1)),
				data:  "benchmark",
			}
		}
	}()

	for i := 0; i < b.N; i++ {
		<-q.OutChan()
	}
}

func BenchmarkQueue_Unordered(b *testing.B) {
	q := NewQueue(nil, 1000)
	defer q.Close()

	b.ResetTimer()
	go func() {
		// 先发送偶数
		for i := 2; i <= b.N; i += 2 {
			q.InChan() <- testMessage{
				nonce: big.NewInt(int64(i)),
				data:  "benchmark",
			}
		}
		// 再发送奇数
		for i := 1; i <= b.N; i += 2 {
			q.InChan() <- testMessage{
				nonce: big.NewInt(int64(i)),
				data:  "benchmark",
			}
		}
	}()

	for i := 0; i < b.N; i++ {
		<-q.OutChan()
	}
}
