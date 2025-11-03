package utils

import (
	"encoding/hex"
	"fmt"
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

// MustSignatureToVRS 解析签名为 v, r, s
func MustSignatureToVRS(signature []byte) (byte, [32]byte, [32]byte) {
	if len(signature) != 65 {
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
