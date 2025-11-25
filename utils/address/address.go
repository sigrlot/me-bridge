package address

import (
	"encoding/hex"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	tronaddr "github.com/fbsobreira/gotron-sdk/pkg/address"
)

func BytesToTronBase58(input []byte) string {
	if len(input) > 21 {
		input = input[len(input)-21:]
	}
	if len(input) == 20 {
		input = append([]byte{0x41}, input...)
	}
	if len(input) != 21 {
		panic(fmt.Errorf("invalid tron address length: %d", len(input)))
	}

	return tronaddr.Address(input).String()
}

func SliceBytesToTronBase58(input [][]byte) []string {
	result := make([]string, len(input))
	for i, v := range input {
		result[i] = BytesToTronBase58(v)
	}
	return result
}

func HexToTronBase58(input string) string {
	address, err := hex.DecodeString(input)
	if err != nil {
		panic(fmt.Errorf("failed to decode hex string: %w", err))
	}

	// 增加Tron地址前缀
	if len(address) == 20 {
		address = append([]byte{0x41}, address...)
	}

	return tronaddr.Address(address).String()
}

func SliceHexToEthAddress(input []string) []common.Address {
	result := make([]common.Address, len(input))
	for i, v := range input {
		result[i] = common.HexToAddress(v)
	}
	return result
}

func Base58ToTronAddress(input string) tronaddr.Address {
	address, err := tronaddr.Base58ToAddress(input)
	if err != nil {
		panic(fmt.Errorf("failed to decode base58 string: %w", err))
	}
	return address
}

func SliceBase58ToTronAddress(input []string) []tronaddr.Address {
	result := make([]tronaddr.Address, len(input))
	for i, v := range input {
		addr := Base58ToTronAddress(v)
		result[i] = addr
	}
	return result
}

func Base58ToEthHex(input string) string {
	address, err := tronaddr.Base58ToAddress(input)
	if err != nil {
		panic(fmt.Errorf("failed to decode base58 string: %w", err))
	}

	// 去掉地址前缀
	if len(address) == 21 {
		address = address[1:]
	}

	return hex.EncodeToString(address)
}

func Base58ToEthAddress(input string) common.Address {
	tronAddr, err := tronaddr.Base58ToAddress(input)
	if err != nil {
		panic(fmt.Errorf("failed to decode base58 address: %w", err))
	}
	// 去掉地址前缀
	if len(tronAddr) == 21 {
		tronAddr = tronAddr[1:]
	}
	return common.BytesToAddress(tronAddr)
}

func SliceBase58ToEthAddress(input []string) []common.Address {
	result := make([]common.Address, len(input))
	for i, addr := range input {
		result[i] = Base58ToEthAddress(addr)
	}

	return result
}
