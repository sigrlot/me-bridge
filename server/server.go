package server

import (
	"context"
	"fmt"
	"math/big"

	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/relay"
)

// Server 支持多链的中继服务
type Server struct {
	relays map[string]*relay.Relay
	logger *log.Logger
}

// ServerHealth 服务健康状态
type ServerHealth struct {
	relays    map[string]*relay.RelayHealth
	IsHealthy bool
	Error     error
}

func NewServer(relays map[string]*relay.Relay) *Server {
	return &Server{
		relays: relays,
		logger: log.WithComponent("server"),
	}
}

// Health 返回所有中继器的健康状态
func (s *Server) Health() (*ServerHealth, error) {
	health := &ServerHealth{
		relays:    make(map[string]*relay.RelayHealth),
		IsHealthy: true,
	}

	for name, bridge := range s.relays {
		bridgeHealth, err := bridge.Health()
		if err != nil {
			s.logger.Error("Failed to get bridge health", map[string]any{
				"bridge": name,
				"error":  err,
			})
			health.IsHealthy = false
			health.Error = fmt.Errorf("bridge %s: %w", name, err)
			continue
		}

		health.relays[name] = bridgeHealth
		if !bridgeHealth.IsHealthy {
			health.IsHealthy = false
		}
	}

	return health, nil
}

// Start 启动所有跨链中继器
func (s *Server) Start(ctx context.Context, heights map[string][2]*big.Int) error {
	s.logger.Info("Starting server with bridges", map[string]any{
		"count": len(s.relays),
	})

	for name, bridge := range s.relays {
		// 获取该中继器的起始高度
		var heightAB, heightBA *big.Int
		if h, ok := heights[name]; ok {
			heightAB = h[0]
			heightBA = h[1]
		}

		s.logger.Info("Starting bridge", map[string]any{
			"name":     name,
			"heightAB": heightAB,
			"heightBA": heightBA,
		})

		if err := bridge.Start(ctx, heightAB, heightBA); err != nil {
			// 回滚：停止已启动的中继器
			s.logger.Error("Failed to start bridge, rolling back", map[string]any{
				"bridge": name,
				"error":  err,
			})
			s.stopStartedBridges(name)
			return fmt.Errorf("failed to start bridge %s: %w", name, err)
		}

		s.logger.Info("Bridge started successfully", map[string]any{
			"name": name,
		})
	}

	s.logger.Info("All bridges started successfully")
	return nil
}

// stopStartedBridges 停止指定中继器之前已启动的所有中继器
func (s *Server) stopStartedBridges(failedBridge string) {
	for name, bridge := range s.relays {
		if name == failedBridge {
			break
		}
		if err := bridge.Stop(); err != nil {
			s.logger.Error("Failed to stop bridge during rollback", map[string]any{
				"bridge": name,
				"error":  err,
			})
		}
	}
}

// Stop 停止所有跨链中继器
func (s *Server) Stop() error {
	s.logger.Info("Stopping server")

	var errs []error
	for name, bridge := range s.relays {
		s.logger.Info("Stopping bridge", map[string]any{"name": name})
		if err := bridge.Stop(); err != nil {
			s.logger.Error("Failed to stop bridge", map[string]any{
				"bridge": name,
				"error":  err,
			})
			errs = append(errs, fmt.Errorf("bridge %s: %w", name, err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("errors stopping bridges: %v", errs)
	}

	s.logger.Info("All bridges stopped successfully")
	return nil
}
