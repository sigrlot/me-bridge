package relay

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
)

type State struct {
	Height     *big.Int
	EventNonce *big.Int
}

// StateManager 状态管理接口
type StateManager interface {
	// Load 加载状态
	Load() (*State, error)

	// Save 保存状态
	Save(state *State) error
}

// FileStateManager 基于文件的状态管理器
type FileStateManager struct {
	filePath string
}

// NewFileStateManager 创建文件状态管理器
func NewFileStateManager(filePath string) *FileStateManager {
	return &FileStateManager{
		filePath: filePath,
	}
}

// Load 从文件加载状态
func (m *FileStateManager) Load() (*State, error) {
	// 如果文件不存在，返回初始状态
	if _, err := os.Stat(m.filePath); os.IsNotExist(err) {
		return &State{
			Height:     big.NewInt(0),
			EventNonce: big.NewInt(0),
		}, nil
	}

	// 读取文件
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read state file: %w", err)
	}

	// 解析 JSON
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to unmarshal state: %w", err)
	}

	return &state, nil
}

// Save 保存状态到文件
func (m *FileStateManager) Save(state *State) error {
	// 序列化为 JSON
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}

	// 写入文件
	if err := os.WriteFile(m.filePath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write state file: %w", err)
	}

	return nil
}
