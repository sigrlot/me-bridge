package tron

import (
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/st-chain/me-bridge-contract/abigen/eth"
)

var DefaultContractABI *abi.ABI

func init() {
	var err error

	DefaultContractABI, err = eth.BridgeLogicETHMetaData.GetAbi()
	if err != nil {
		panic(err)
	}
}

// Contract 表示 BSC 上的智能合约信息
type Contract struct {
	Address string
	ABI     *abi.ABI
}

func NewContract(address string, ABI *abi.ABI) *Contract {
	return &Contract{
		Address: address,
		ABI:     ABI,
	}
}
