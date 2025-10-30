package utils

import "math/big"

// CalculateQuorum 计算给定验证器数量 n 所需的法定人数 (2f + 1)
func CalculateQuorum(n *big.Int) *big.Int {
	twoN := new(big.Int).Mul(n, big.NewInt(2))
	quorum := new(big.Int).Div(twoN, big.NewInt(3))
	quorum.Add(quorum, big.NewInt(1))
	return quorum
}
