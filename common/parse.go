package common

import (
	"encoding/hex"
	"fmt"
	"math/big"
)

// StringToBytes 字符串转字节切片
func StringToBytes(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// StringToUint64 字符串转uint64
func StringToUint64(s string) uint64 {
	var v uint64
	_, err := fmt.Sscan(s, &v)
	if err != nil {
		panic(err)
	}
	return v
}

// SignatureToVRS 解析签名为 v, r, s
func SignatureToVRS(signature string) (byte, [32]byte, [32]byte) {
	sigBytes, err := hex.DecodeString(signature)
	if err != nil {
		panic(fmt.Errorf("failed to decode signature: %w", err))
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

	return v, r, s
}

// SliceUint64ToBigInt 转换 uint64 切片为 big.Int 切片
func SliceUint64ToBigInt(input []uint64) []*big.Int {
	result := make([]*big.Int, len(input))
	for i, v := range input {
		result[i] = new(big.Int).SetUint64(v)
	}
	return result
}

// SliceBigIntToUint64 转换 big.Int 切片为 uint64 切片
func SliceBigIntToUint64(input []*big.Int) []uint64 {
	result := make([]uint64, len(input))
	for i, v := range input {
		result[i] = v.Uint64()
	}
	return result
}

func SliceStringToBigInt(input []string) []*big.Int {
	result := make([]*big.Int, len(input))
	for i, v := range input {
		bigIntValue, ok := new(big.Int).SetString(v, 10)
		if !ok {
			panic(fmt.Errorf("failed to convert string to big.Int: %s", v))
		}
		result[i] = bigIntValue
	}
	return result
}

func SliceBigIntToString(input []*big.Int) []string {
	result := make([]string, len(input))
	for i, v := range input {
		result[i] = v.String()
	}
	return result
}
