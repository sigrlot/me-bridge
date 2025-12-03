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

// GetStartHeight 获取源端启动块高（源端最后一笔的跨入交易所属区块）
func (c *Client) GetStartHeight() (remoteHeight uint64, err error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()

	blockHeightResp, err := c.gravity.LastEventBlockHeightByAddr(ctx, &gravitypes.QueryLastEventBlockHeightByAddrRequest{
		ChainName:      c.bridgeInfo.RemoteNetwork,
		RelayerAddress: c.bridgeInfo.RelayerAddress,
	})
	if err != nil {
		return 0, fmt.Errorf("failed to get start points: %w", err)
	}

	return blockHeightResp.BlockHeight, nil
}
