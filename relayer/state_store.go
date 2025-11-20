package relayer

import (
	"encoding/json"
	"fmt"
	"os"
)

// StateStore 状态存储器接口
type StateStore interface {
	// Load 加载状态
	Load() (*RelayStatus, error)

	// Save 保存状态
	Save(state *RelayStatus) error
}

// FileStateStore 基于文件的状态管理器
type FileStateStore struct {
	relayName string

	filePath string
}

// NewFileStateStore 创建文件状态管理器
func NewFileStateStore(relayName string) *FileStateStore {
	filePath := fmt.Sprintf("%s/relay-state.json", relayName)
	return &FileStateStore{
		relayName: relayName,
		filePath:  filePath,
	}
}

// Load 从文件加载状态
func (s *FileStateStore) Load() (*RelayStatus, error) {
	if _, err := os.Stat(s.filePath); err != nil {
		return nil, fmt.Errorf("failed to stat state file: %w", err)
	}
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read state file: %w", err)
	}

	var state RelayStatus
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to unmarshal state: %w", err)
	}
	return &state, nil
}

// Save 保存状态到文件
func (s *FileStateStore) Save(state *RelayStatus) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}
	if err := os.WriteFile(s.filePath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write state file: %w", err)
	}
	return nil
}
