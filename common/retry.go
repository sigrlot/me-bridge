package common

import (
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/st-chain/me-bridge/log"
)

// ConditionRetry 带条件判断的通用重试方法
func ConditionRetry[T any](maxRetries int, waitDuration time.Duration, fn func() (result T, err error), errCondition func(err error) bool) (result T, err error) {
	for i := 0; i < maxRetries; i++ {
		if result, err = fn(); err == nil || i >= maxRetries {
			return result, err
		}

		if errCondition != nil && !errCondition(err) {
			return result, err
		}

		log.Debug("Retrying function", map[string]any{
			"attempt":  i + 1,
			"function": runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name(),
			"error":    err.Error(),
		})
		time.Sleep(waitDuration)
	}

	return result, err
}

// IsConnErrs 判断错误是否为连接相关错误
func IsConnErrs(err error) bool {
	if err == nil {
		return false
	}

	keywords := []string{
		"connection", // connection refused、connection reset
		"network",
		"requests", // too many requests
		"unreachable",
		"exceeded", // limit exceeded、context deadline exceeded
		"timeout",
	}

	errMsg := err.Error()
	for _, key := range keywords {
		if strings.Contains(errMsg, key) {
			return true
		}
	}

	return false
}
