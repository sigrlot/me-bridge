package meta

import (
	"context"
	"fmt"

	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

type BridgeInfo struct {
	GravityId      string
	RelayerAddress string
	RemoteNetwork  string
	RemoteChainID  string
	RemoteContract string
}

// GetStartPoints 获取当前链上已确认的跨链区块状态
func (c *Client) GetStartPoints() (height, remoteHeight uint64, err error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	observedResp, err := c.gravity.LastObservedBlockHeight(ctx, &gravitypes.QueryLastObservedBlockHeightRequest{
		ChainName: c.bridgeInfo.RemoteNetwork,
	})

	blockHeightResp, err := c.gravity.LastEventBlockHeightByAddr(ctx, &gravitypes.QueryLastEventBlockHeightByAddrRequest{
		ChainName:      c.bridgeInfo.RemoteNetwork,
		RelayerAddress: c.bridgeInfo.RelayerAddress,
	})
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get start points: %w", err)
	}

	return observedResp.BlockHeight, blockHeightResp.BlockHeight, nil
}
