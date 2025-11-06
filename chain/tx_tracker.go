package chain

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/st-chain/me-bridge/log"
)

type TxChecker interface {
	// CheckTransaction 检查交易状态
	CheckTransaction(ctx context.Context, trackedTx *TrackedTx) (err error)
}

// TxTracker 交易跟踪器
// TODO: 支持全量交易结果入库，可能影响性能
type TxTracker struct {
	mu        sync.RWMutex
	trackedTx TrackedTx // 当前跟踪的交易

	txChecker TxChecker
	errCh     chan error

	maxWaitingTime time.Duration // 最大交易结果等待时间
	// stuckTimeout time.Duration // 交易卡住判定时间

	resultCh chan struct{}
	stopCh   chan struct{}
	wg       sync.WaitGroup
	logger   *log.Logger
}

// TrackedTx 被跟踪的交易
type TrackedTx struct {
	Hash    string
	Nonce   uint64
	Address string
	Success bool
	Error   error

	// SubmitAt time.Time  // 提交时间,在交易重新提交时更新
}

// NewTxTracker 创建新的交易跟踪器
func NewTxTracker(checker TxChecker, maxWaitingTime time.Duration) *TxTracker {
	if maxWaitingTime == 0 {
		maxWaitingTime = 120 * time.Minute
	}

	return &TxTracker{
		txChecker:      checker,
		maxWaitingTime: maxWaitingTime,

		resultCh: make(chan struct{}, 1),
		stopCh:   make(chan struct{}),
		logger:   log.WithComponent("tx-tracker"),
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
func (t *TxTracker) Start(errCh chan error) {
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

// checkTransaction 检查交易状态,并将结果发送到相应的通道client
func (t *TxTracker) checkTransaction(ctx context.Context) {
	t.mu.RLock()
	tx := t.trackedTx
	t.mu.RUnlock()

	err := t.txChecker.CheckTransaction(ctx, &tx)
	if err != nil {
		t.errCh <- err
	}

	if tx.Error != nil {
		t.errCh <- fmt.Errorf("tx %s failed: %w", tx.Hash, tx.Error)
	}

	t.resultCh <- struct{}{}
}
