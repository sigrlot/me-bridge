package common

import (
	"errors"
	"math/big"
)

// CalculateQuorum 计算给定验证器数量 n 所需的法定人数 (n - f)
func CalculateQuorum(n *big.Int) (*big.Int, error) {
	if n.Cmp(big.NewInt(0)) <= 0 {
		return nil, errors.New("validator count must be greater than 0")
	}

	// f = ⌊(n-1)/3⌋
	f := new(big.Int).Div(new(big.Int).Sub(n, big.NewInt(1)), big.NewInt(3))
	// quorum = n - f
	quorum := new(big.Int).Sub(n, f)
	return quorum, nil
}
