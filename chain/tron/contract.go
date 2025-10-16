package tron

import "math/big"

// GetInState 获取跨入状态信息
func (c *Client) GetInState() (*big.Int, *big.Int) {
	// TODO: 实现实际的跨入序列号逻辑
	return big.NewInt(0), big.NewInt(int64(c.latestHeight))
}

// GetPerOutState 获取预跨出状态信息（跨入端不需要实现）
func (c *Client) GetPerOutState() (*big.Int, *big.Int) {
	// 跨入端不需要实现
	return big.NewInt(0), big.NewInt(0)
}

// GetBatchOutState 获取批量跨出状态信息
func (c *Client) GetBatchOutState() (*big.Int, *big.Int) {
	// TODO: 实现实际的批量跨出序列号逻辑
	return big.NewInt(0), big.NewInt(0)
}
