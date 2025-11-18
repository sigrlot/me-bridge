package utils

import (
	"encoding/hex"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	tronaddr "github.com/fbsobreira/gotron-sdk/pkg/address"
)

// MustStringToBytes 字符串转字节切片
func MustStringToBytes(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// MustStringToUint64 字符串转uint64
func MustStringToUint64(s string) uint64 {
	var v uint64
	_, err := fmt.Sscan(s, &v)
	if err != nil {
		panic(err)
	}
	return v
}

// SignatureToVRS 解析签名为 v, r, s
func SignatureToVRS(signature string) (byte, [32]byte, [32]byte, error) {
	sigBytes, err := hex.DecodeString(signature)
	if err != nil {
		return 0, [32]byte{}, [32]byte{}, fmt.Errorf("failed to decode signature: %w", err)
	}

	if len(sigBytes) != 65 {
		panic("invalid signature")
	}
	var v uint8
	var r [32]byte
	var s [32]byte

	copy(r[:], signature[:32])
	copy(s[:], signature[32:64])
	v = signature[64]
	if v == 0 || v == 1 {
		v += 27
	}

	return v, r, s, nil
}

// ToBigInts 转换 uint64 切片为 big.Int 切片
func ToBigInts(input []uint64) []*big.Int {
	result := make([]*big.Int, len(input))
	for i, v := range input {
		result[i] = new(big.Int).SetUint64(v)
	}
	return result
}

// ToUint64s 转换 big.Int 切片为 uint64 切片
func ToUint64s(input []*big.Int) []uint64 {
	result := make([]uint64, len(input))
	for i, v := range input {
		result[i] = v.Uint64()
	}
	return result
}

func ToEthAddresses(input []string) []common.Address {
	result := make([]common.Address, len(input))
	for i, v := range input {
		result[i] = common.HexToAddress(v)
	}
	return result
}

func SliceBase58ToAddress(input []string) []tronaddr.Address {
	result := make([]tronaddr.Address, len(input))
	for i, v := range input {
		addr, err := tronaddr.Base58ToAddress(v)
		if err != nil {
			panic(err)
		}
		result[i] = addr
	}
	return result
}
