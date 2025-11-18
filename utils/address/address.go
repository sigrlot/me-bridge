package address

import (
	"encoding/hex"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	tronaddr "github.com/fbsobreira/gotron-sdk/pkg/address"
)

func BytesToTronBase58(address []byte) string {
	if len(address) > 21 {
		address = address[len(address)-21:]
	}
	if len(address) == 20 {
		address = append([]byte{0x41}, address...)
	}

	return tronaddr.Address(address).String()
}

func HexToTronBase58(input string) (string, error) {
	address, err := hex.DecodeString(input)
	if err != nil {
		return "", fmt.Errorf("failed to decode hex string: %w", err)
	}

	// 增加Tron地址前缀
	if len(address) == 20 {
		address = append([]byte{0x41}, address...)
	}

	return tronaddr.Address(address).String(), nil
}

func Base58ToEthHex(input string) (string, error) {
	address, err := tronaddr.Base58ToAddress(input)
	if err != nil {
		return "", fmt.Errorf("failed to decode base58 string: %w", err)
	}

	// 去掉地址前缀
	if len(address) == 21 {
		address = address[1:]
	}

	return hex.EncodeToString(address), nil
}

func MustBase58ToEthAddress(address string) common.Address {
	tronAddr, err := tronaddr.Base58ToAddress(address)
	if err != nil {
		panic(fmt.Errorf("failed to decode base58 address: %w", err))
	}
	// 去掉地址前缀
	if len(tronAddr) == 21 {
		tronAddr = tronAddr[1:]
	}
	return common.BytesToAddress(tronAddr)
}

func SliceBase58ToEthAddress(addresses []string) []common.Address {
	result := make([]common.Address, len(addresses))
	for i, addr := range addresses {
		result[i] = MustBase58ToEthAddress(addr)
	}

	return result
}
