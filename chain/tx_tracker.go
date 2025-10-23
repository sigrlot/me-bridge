package chain

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
)

// TrackedTx 被跟踪的交易
type TrackedTx struct {
	Hash    string
	Nonce   uint64
	Address string
	Success bool
	Error   error

	// SubmitAt time.Time  // 提交时间,在交易重新提交时更新
}

// TxTracker 交易跟踪器
type TxTracker struct {
	mu        sync.RWMutex
	trackedTx TrackedTx // 当前跟踪的交易

	client Client
	errCh  chan error

	maxWaitingTime time.Duration // 最大交易结果等待时间
	// stuckTimeout time.Duration // 交易卡住判定时间

	resultCh chan struct{}
	stopCh   chan struct{}
	wg       sync.WaitGroup
	logger   *log.Logger
}

// NewTxTracker 创建新的交易跟踪器
func NewTxTracker(client Client, maxWaitingTime time.Duration, errCh chan error) *TxTracker {
	return &TxTracker{
		client: client,
		errCh:  errCh,

		maxWaitingTime: maxWaitingTime,
		resultCh:       make(chan struct{}, 1),
		stopCh:         make(chan struct{}),
		logger:         log.WithComponent("tx-tracker"),
	}
}

// Track 开始跟踪一个交易
func (t *TxTracker) Track(txHash, addres string, nonce uint64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.trackedTx = TrackedTx{
		Hash:    txHash,
		Nonce:   nonce,
		Address: addres,
	}
}

// Start 启动交易跟踪器
func (t *TxTracker) Start() {
	t.wg.Add(1)
	go t.monitorLoop()

	t.logger.Info("tx tracker started")
}

// Stop 停止交易跟踪器
func (t *TxTracker) Stop() {
	select {
	case <-t.stopCh:
	default:
		close(t.stopCh)
	}
	t.wg.Wait()
	t.logger.Info("tx tracker stopped")
}

// monitorLoop 监控所有跟踪的交易
func (t *TxTracker) monitorLoop() {
	defer t.wg.Done()

	for {
		ctx, cancel := context.WithTimeout(context.Background(), t.maxWaitingTime)
		defer cancel()

		select {
		case <-t.stopCh:
			cancel()
			return
		case <-t.resultCh:
			go t.checkTransaction(ctx)
		}
	}
}

// checkTransaction 检查交易状态,并将结果发送到相应的通道
func (t *TxTracker) checkTransaction(ctx context.Context) {
	t.mu.RLock()
	tx := t.trackedTx
	t.mu.RUnlock()

	err := t.client.CheckTransaction(ctx, &tx)
	if err != nil {
		t.errCh <- err
	}

	if tx.Error != nil {
		t.errCh <- fmt.Errorf("tx %s failed: %w", tx.Hash, tx.Error)
	}

	t.resultCh <- struct{}{}
}
