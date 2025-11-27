package chain

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/st-chain/me-bridge/log"
)

type TxHandler interface {
	// CheckTransaction 检查交易状态
	CheckTransaction(trackedTx *TrackedTx, timeout time.Duration) (err error)

	// HandleTxError 处理交易错误
	HandleTxError(err error) error
}

// TxTracker 交易跟踪器
// TODO: 支持全量交易结果入库，可能影响性能
type TxTracker struct {
	network   string
	trackedTx atomic.Pointer[TrackedTx] // 当前跟踪的交易
	txHandler TxHandler
	errCh     chan error
	logger    *log.Logger

	maxWaitingTime time.Duration // 最大交易结果等待时间
	// stuckTimeout time.Duration // 交易卡住判定时间

	resultCh chan struct{}
	stopCh   chan struct{}
	wg       sync.WaitGroup

	mu sync.RWMutex
}

// TrackedTx 被跟踪的交易
type TrackedTx struct {
	Hash    string
	Nonce   uint64
	Address string
	Success bool
	// Error   error // 目前仅能获取交易是否成功，失败信息需要模拟执行交易获取
	// SubmitAt time.Time  // 提交时间,在交易重新提交时更新
}

// NewTxTracker 创建新的交易跟踪器
func NewTxTracker(network string, checker TxHandler, maxWaitingTime time.Duration) *TxTracker {
	if maxWaitingTime == 0 {
		maxWaitingTime = 120 * time.Minute
	}

	return &TxTracker{
		network:        network,
		txHandler:      checker,
		maxWaitingTime: maxWaitingTime,

		resultCh: make(chan struct{}, 1),
		stopCh:   make(chan struct{}),
		logger:   log.WithComponent(fmt.Sprintf("%s-tx-tracker", network)),
	}
}

// Track 开始跟踪一个交易
func (t *TxTracker) Track(txHash, address string, nonce uint64) {
	t.trackedTx.Store(&TrackedTx{
		Hash:    txHash,
		Nonce:   nonce,
		Address: address,
	})
}

// Start 启动交易跟踪器
func (t *TxTracker) Start(errCh chan error) {
	t.logger.Info("Tx tracker starting")
	t.errCh = errCh

	t.wg.Add(1)
	go t.monitorLoop()

	t.logger.Info("Tx tracker started")
}

// Stop 停止交易跟踪器
func (t *TxTracker) Stop() {
	t.logger.Info("Tx tracker stopping")
	select {
	case <-t.stopCh:
	default:
		close(t.stopCh)
	}
	t.wg.Wait()
	t.logger.Info("Tx tracker stopped")
}

// monitorLoop 监控所有跟踪的交易
func (t *TxTracker) monitorLoop() {
	defer t.wg.Done()

	// TODO: 实现并行交易跟踪，或者改成串行模式
	t.resultCh <- struct{}{}
	for {
		select {
		case <-t.stopCh:
			return
		case <-t.resultCh:
			go t.checkTransaction()
		}
	}
}

// checkTransaction 检查交易状态,并将结果发送到相应的通道
func (t *TxTracker) checkTransaction() {
	if t.trackedTx.Load() == nil {
		time.Sleep(1 * time.Second)
		t.resultCh <- struct{}{}

		return // 没有跟踪的交易
	}

	tx := t.trackedTx.Load()
	t.logger.Debug("transaction tracking", map[string]any{
		"txHash": tx.Hash,
	})

	// 检查交易状态
	var errMsg string
	err := t.txHandler.CheckTransaction(tx, t.maxWaitingTime)
	if err != nil {
		// 处理交易错误
		if handledErr := t.txHandler.HandleTxError(err); handledErr != nil {
			// 上报错误
			errMsg = handledErr.Error()
			t.errCh <- fmt.Errorf("get transaction %s receipt failed: %w", tx.Hash, handledErr)
		}
	} else if !tx.Success {
		t.errCh <- fmt.Errorf("transaction %s failed", tx.Hash)
	}

	// 记录交易结果（目前仅能确定交易是否成功，失败原因需要模拟执行）
	t.logger.Info("transaction tracked", map[string]any{
		"txHash":  tx.Hash,
		"success": tx.Success,
		"error":   errMsg,
	})

	t.trackedTx.Store(nil)
	t.resultCh <- struct{}{}
}
