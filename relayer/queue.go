package relayer

import (
	"container/heap"
	"sync"
	"sync/atomic"
)

// Queue 是支持并发的有序消息队列
type Queue struct {
	name       string // 队列名称
	bufferSize int    // 缓冲区大小

	in        chan Message  // 输入通道
	out       chan Message  // 输出通道
	buffer    *messageHeap  // 优先队列缓存乱序到达的消息
	nextNonce atomic.Uint64 // 期望的下一个 nonce
	mu        sync.Mutex
	stopCh    chan struct{}
	wg        sync.WaitGroup
	closed    bool
}

// QueueStatus 表示队列的当前状态
type QueueStatus struct {
	Name       string // 队列名称整个 builder 没完成
	BufferSize int    // 缓冲区消息数量
	NextNonce  uint64 // 期望的下一个 nonce
	InLen      int    // 输入通道消息数量
	OutLen     int    // 输出通道消息数量
	IsClosed   bool   // 队列是否已关闭
	LastUpdate int64  // 上次更新时间戳
}

// messageHeap 实现 heap.Interface，用于按 nonce 排序
type messageHeap []Message

func (h messageHeap) Len() int { return len(h) }

func (h messageHeap) Less(i, j int) bool {
	// 按 nonce 升序排列
	return h[i].GetNonce() < h[j].GetNonce()
}

func (h messageHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *messageHeap) Push(x interface{}) {
	*h = append(*h, x.(Message))
}

func (h *messageHeap) Pop() interface{} {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[0 : n-1]
	return item
}

// NewQueue 创建新的有序队列
func NewQueue(nextNonce uint64, buffer int) *Queue {
	q := &Queue{
		in:     make(chan Message, buffer),
		out:    make(chan Message, buffer),
		stopCh: make(chan struct{}),
		buffer: &messageHeap{},
	}
	q.nextNonce.Store(nextNonce)

	heap.Init(q.buffer)

	q.wg.Add(1)
	go q.run()

	return q
}

// InChan 返回输入通道，用于发送消息到队列
func (q *Queue) InChan() chan<- Message {
	return q.in
}

// OutChan 返回输出通道，用于接收有序的消息
func (q *Queue) OutChan() <-chan Message {
	return q.out
}

// run 是队列的主循环，负责排序和转发消息
func (q *Queue) run() {
	defer q.wg.Done()

	for {
		select {
		case <-q.stopCh:
			return

		case msg := <-q.in:
			q.handleMessage(msg)

			// 尝试从缓冲区中取出可以发送的消息
			q.flushBuffer()
		}
	}
}

// handleMessage 处理接收到的消息
func (q *Queue) handleMessage(msg Message) {
	q.mu.Lock()
	defer q.mu.Unlock()

	// 验证消息的 nonce
	if msg.Verify(q.nextNonce.Load()) {
		// nonce 匹配，直接发送
		q.sendMessage(msg)
		return
	}

	nonce := msg.GetNonce()
	// 如果 nonce 大于期望值，放入缓冲区等待
	if nonce > q.nextNonce.Load() {
		heap.Push(q.buffer, msg)
		return
	}

	// nonce 小于期望值，说明是重复消息或过期消息，忽略
}

// flushBuffer 尝试从缓冲区发送可以发送的消息
func (q *Queue) flushBuffer() {
	q.mu.Lock()
	defer q.mu.Unlock()

	for q.buffer.Len() > 0 {
		// 查看堆顶元素（最小的 nonce）
		msg := (*q.buffer)[0]

		// 使用消息自己的验证逻辑
		if msg.Verify(q.nextNonce.Load()) {
			heap.Pop(q.buffer)
			q.sendMessage(msg)
		} else {
			// 否则还需要等待前面的消息
			break
		}
	}
}

// sendMessage 发送消息并更新 nextNonce
// 注意：调用此方法时必须持有锁
func (q *Queue) sendMessage(msg Message) {
	select {
	case q.out <- msg:
		// 更新期望的下一个 nonce
		q.nextNonce.Add(1)
	case <-q.stopCh:
		// 队列已关闭
		return
	}
}

// GetNextNonce 返回期望的下一个 nonce
func (q *Queue) GetNextNonce() uint64 {
	return q.nextNonce.Load()
}

// GetBufferSize 返回缓冲区中的消息数量
func (q *Queue) GetBufferSize() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.buffer.Len()
}

// Status 返回队列当前状态
func (q *Queue) Status() QueueStatus {
	q.mu.Lock()
	defer q.mu.Unlock()
	status := QueueStatus{
		Name:       q.name,
		NextNonce:  q.nextNonce.Load(),
		BufferSize: q.buffer.Len(),
		InLen:      len(q.in),
		OutLen:     len(q.out),
		IsClosed:   q.closed,
	}
	return status
}

// Close 关闭队列
func (q *Queue) Close() {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.closed = true
	q.mu.Unlock()

	close(q.stopCh)
	q.wg.Wait()
	close(q.out)
}
