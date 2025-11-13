package meta

import (
	"context"
	"fmt"

	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

type BridgeInfo struct {
	GravityId      string
	RemoteNetwork  string
	RemoteChainID  string
	RemoteContract string
}

// GetStartPoints 获取当前链上已确认的跨链区块状态
func (c *Client) GetStartPoints() (height, remoteHeight uint64, err error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	resp, err := c.gravity.LastObservedBlockHeight(ctx, &gravitypes.QueryLastObservedBlockHeightRequest{
		ChainName: c.bridgeInfo.RemoteNetwork,
	})
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get start points: %w", err)
	}

	 

	return resp.BlockHeight, resp.ExternalBlockHeight, nil
}
