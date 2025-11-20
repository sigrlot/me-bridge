package errors

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

var nonceTooLowRegex = regexp.MustCompile(`got (\d+), expected (\d+)`)

// AssetErrNonceTooLow 判断错误是否为EventNonce过低
func AssetEventNonceTooLow(err error) (bool, error) {
	if err == nil {
		return false, nil
	}

	if !strings.Contains(err.Error(), gravitypes.ErrNonContinuousEventNonce.Error()) {
		return false, nil
	}

	// 使用正则表达式提取 got 和 expected 的值
	matches := nonceTooLowRegex.FindStringSubmatch(err.Error())

	if len(matches) != 3 {
		return true, fmt.Errorf("failed to parse nonce values from error")
	}

	gotNonce, goterr := strconv.Atoi(matches[1])
	expectedNonce, experr := strconv.Atoi(matches[2])
	if goterr != nil || experr != nil {
		return true, fmt.Errorf("failed to convert nonce values from error")
	}

	return gotNonce < expectedNonce, nil
}
