package relayer

import (
	"encoding/json"
	"fmt"
	"os"
)

// StateManager 状态管理接口
type StateManager interface {
	// Load 加载状态
	Load() (*RelayStatus, error)

	// Save 保存状态
	Save(state *RelayStatus) error
}

// FileStateManager 基于文件的状态管理器
type FileStateManager struct {
	relayName string

	filePath string
}

// NewFileStateManager 创建文件状态管理器
func NewFileStateManager(relayName string) *FileStateManager {
	filePath := fmt.Sprintf("%s/relay-state.json", relayName)
	return &FileStateManager{
		relayName: relayName,
		filePath:  filePath,
	}
}

// Load 从文件加载状态
func (m *FileStateManager) Load() (*RelayStatus, error) {
	if _, err := os.Stat(m.filePath); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(m.filePath)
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
func (m *FileStateManager) Save(state *RelayStatus) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}
	if err := os.WriteFile(m.filePath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write state file: %w", err)
	}
	return nil
}
