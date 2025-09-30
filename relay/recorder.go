package relay

type TxRecorder struct{}

func NewTxRecorder(nonce uint64) *TxRecorder {
	return &TxRecorder{}
}
