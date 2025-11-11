package meta

import (
	"context"
	"fmt"

	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// GetRemoteInfo 获取远端信息
func (c *Client) GetRemoteInfo() (network string) {
	return "bsc"
}

// GetStartPoints 获取当前链上已确认的跨链区块状态
func (c *Client) GetStartPoints() (height, remoteHeight uint64, err error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	network := c.GetRemoteInfo()
	resp, err := c.gravity.LastObservedBlockHeight(ctx, &gravitypes.QueryLastObservedBlockHeightRequest{
		ChainName: network,
	})
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get start points: %w", err)
	}

	return resp.BlockHeight, resp.ExternalBlockHeight, nil
}

// GetPendingSendToExternal 获取待发送到外部的信息
func (c *Client) GetPendingSendToExternal() {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	c.gravity.GetPendingSendToExternal(ctx, &gravitypes.QueryPendingSendToExternalRequest{
		ChainName: c.GetRemoteInfo(),
	})
}