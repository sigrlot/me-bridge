package common

import (
	"fmt"
	"reflect"
	"runtime"
	"time"

	"github.com/st-chain/me-bridge/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

// NewGrpcClient 创建 gRPC 连接
func NewGrpcClient(target string, timeout time.Duration) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             timeout,
			PermitWithoutStream: true,
		}),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  1 * time.Second,
				Multiplier: 1.6,
				MaxDelay:   120 * time.Second,
			},
			MinConnectTimeout: timeout,
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallSendMsgSize(100*1024*1024),
			grpc.MaxCallRecvMsgSize(100*1024*1024),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to grpc target: %w", err)
	}

	return conn, nil
}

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
