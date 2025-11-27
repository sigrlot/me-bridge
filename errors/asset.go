package errors

import (
	"regexp"
	"strconv"
	"strings"

	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

var nonceRegex = regexp.MustCompile(`got (\d+), expected (\d+)`)

// AssetErrNonceTooLow 判断错误是否为EventNonce过低
func AssetEventNonceTooLow(err error) bool {
	if err == nil {
		return false
	}

	if !strings.Contains(err.Error(), gravitypes.ErrNonContinuousEventNonce.Error()) {
		return false
	}

	// 使用正则表达式提取 got 和 expected 的值
	matches := nonceRegex.FindStringSubmatch(err.Error())

	if len(matches) != 3 {
		return false
	}

	gotNonce, goterr := strconv.Atoi(matches[1])
	expectedNonce, experr := strconv.Atoi(matches[2])
	if goterr != nil || experr != nil {
		return false
	}

	return gotNonce < expectedNonce
}

// AssetEventNonceTooHeight 判断错误是否为EventNonce过高
func AssetEventNonceTooHeight(err error) bool {
	if err == nil {
		return false
	}

	if !strings.Contains(err.Error(), gravitypes.ErrNonContinuousEventNonce.Error()) {
		return false
	}

	// 使用正则表达式提取 got 和 expected 的值
	matches := nonceRegex.FindStringSubmatch(err.Error())

	if len(matches) != 3 {
		return false
	}

	gotNonce, goterr := strconv.Atoi(matches[1])
	expectedNonce, experr := strconv.Atoi(matches[2])
	if goterr != nil || experr != nil {
		return false
	}

	return gotNonce > expectedNonce
}
