package server

import (
	"log"

	"github.com/st-chain/me-bridge/relay"
	"github.com/st-chain/me-bridge/types"
)

type Server struct {
	Relays map[string]*relay.Relay

	ErrorHandler types.ErrorHandler
	logger       *log.Logger
}

func (s *Server) Status() string {
	return "running"
}

func (s *Server) Start() error {
	for _, relay := range s.Relays {
		if err := relay.Start(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) HandleError(err error, metadata map[string]interface{}) error {
	s.logger.Println("handling error", metadata, map[string]any{
		"error": err,
	})

	// 调用错误处理器
	if s.ErrorHandler != nil {
		s.ErrorHandler.HandleError(nil, err, metadata)
	}

	return err
}

func (s *Server) Stop() {
	for _, relay := range s.Relays {
		relay.Stop()
	}
}
