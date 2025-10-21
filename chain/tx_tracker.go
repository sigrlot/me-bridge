package chain

import (
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/st-chain/me-bridge/log"
)

// TrackedTx 被跟踪的交易
type TrackedTx struct {
	Hash      common.Hash
	Nonce     uint64
	Address   string
	SubmitAt  time.Time
	Error     error
	UpdatedAt time.Time
}

// TxTracker 交易跟踪器
type TxTracker struct {
	mu        sync.RWMutex
	trackedTx string // 当前跟踪的交易
	// nextTx    string // 下一个待跟踪的交易
	txAddress string // 跟踪的地址

	client Client

	stuckTimeout time.Duration // 交易卡住判定时间
	maxTrackTime time.Duration // 最大跟踪时间

	stopCh chan struct{}
	wg     sync.WaitGroup
	logger *log.Logger
}

// NewTxTracker 创建新的交易跟踪器
func NewTxTracker(client Client, address string, stuckTimeout, maxTrackTime time.Duration) *TxTracker {
	return &TxTracker{
		client:       client,
		txAddress:    address,
		stuckTimeout: stuckTimeout,
		maxTrackTime: maxTrackTime,
		stopCh:       make(chan struct{}),
		logger:       log.WithComponent("tx-tracker"),
	}
}

// Track 开始跟踪一个交易
func (t *TxTracker) Track(txHash string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.trackedTx = txHash
}

// Start 启动交易跟踪器
func (t *TxTracker) Start() {
	t.wg.Add(1)
	go t.monitorLoop()
	t.logger.Info("tx tracker started", map[string]any{
		"address": t.txAddress,
	})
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

	ticker := time.NewTicker(t.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-t.stopCh:
			return
		case <-ticker.C:
			t.checkTransactions()
		}
	}
}

// checkTransactions 检查交易状态
func (t *TxTracker) checkTransactions() bool {
	t.mu.RLock()
	tx := t.trackedTx
	t.mu.RUnlock()

	_, err := t.client.WaitTransactionReceipt(tx)
	if err != nil {
		return false
	}

	// TODO: 解析处理交易回执
	return true
}
