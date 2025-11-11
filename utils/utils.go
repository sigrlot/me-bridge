package utils

import (
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

// CleanGrpcTarget 清理 gRPC 目标地址，移除 http:// 或 https:// 前缀
func CleanGrpcTarget(target string) string {
	target = strings.TrimPrefix(target, "http://")
	target = strings.TrimPrefix(target, "https://")
	return target
}

// NewGrpcClient 创建 gRPC 连接
func NewGrpcClient(target string, timeout time.Duration) (*grpc.ClientConn, error) {
	// 清理目标地址
	target = CleanGrpcTarget(target)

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
		return nil, err
	}

	return conn, nil
}
