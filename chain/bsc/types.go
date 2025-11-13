package bsc

import (
	ethabi "github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/st-chain/me-bridge-contract/abigen/eth"
)

var BridgeABI *ethabi.ABI

func init() {
	var err error

	BridgeABI, err = eth.BridgeLogicMetaData.GetAbi()
	if err != nil {
		panic(err)
	}
}

// Contract 表示 BSC 上的智能合约信息
type Contract struct {
	Address string
	ABI     *ethabi.ABI
}

func NewContract(address string, abi *ethabi.ABI) *Contract {
	return &Contract{
		Address: address,
		ABI:     abi,
	}
}
