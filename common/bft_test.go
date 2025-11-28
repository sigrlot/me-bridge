package common

import (
	"math/big"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCalculateQuorum(t *testing.T) {
	// 测试异常参数情况
	t.Run("Invalid validator count", func(t *testing.T) {
		testCases := []int64{0, -1}
		for _, n := range testCases {
			_, err := CalculateQuorum(big.NewInt(n))
			assert.Error(t, err, "Should return error for n=%d", n)
		}
	})

	// 测试拜占庭容错
	t.Run("BFT properties", func(t *testing.T) {
		testCases := []struct {
			n int64
			f int64
		}{
			{n: 1, f: 0}, // 1 = 0*0 + 1
			{2, 0},       // 2 = 0*0 + 2
			{3, 0},       // 3 = 0*0 + 3
			{4, 1},       // 4 = 3*1 + 1
			{5, 1},       // 5 = 3*1 + 2
			{6, 1},       // 6 = 3*1 + 3
			{7, 2},       // 7 = 3*2 + 1
			{8, 2},       // 8 = 3*2 + 2
			{9, 2},       // 9 = 3*2 + 3
			{10, 3},      // 10 = 3*3 + 1
			{13, 4},      // 13 = 3*4 + 1
			{16, 5},      // 16 = 3*5 + 1
			{19, 6},      // 19 = 3*6 + 1
			{22, 7},      // 22 = 3*7 + 1
			{100, 33},    // 100 = 3*33 + 1
		}

		for _, tc := range testCases {
			quorum, err := CalculateQuorum(big.NewInt(tc.n))
			assert.NoError(t, err, "Should not return error for n=%d", tc.n)

			expectedQuorum := big.NewInt(tc.n - tc.f)
			assert.True(t, quorum.Cmp(expectedQuorum) == 0,
				"For %d validators with max %d faults, quorum %s should be == %s",
				tc.n, tc.f, quorum.String(), expectedQuorum.String())
		}
	})
}
