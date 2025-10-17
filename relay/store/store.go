package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// StatusStore 用于持久化存储区块处理进度
type StatusStore interface {
	// GetLastBlock 获取最后处理的区块号
	GetLastBlock(chain string) (uint64, error)
	// SetLastBlock 设置最后处理的区块号
	SetLastBlock(chain string, blockNumber uint64) error
	// Close 关闭存储
	Close() error
}

// FileStore 基于文件的区块存储实现
type FileStore struct {
	dataDir string
	mu      sync.RWMutex
	cache   map[string]uint64 // 内存缓存，减少文件读取
}

// blockData 存储格式
type blockData struct {
	Chain       string `json:"chain"`
	BlockNumber uint64 `json:"block_number"`
}

// NewFileStore 创建新的文件存储
func NewFileStore(dataDir string) (*FileStore, error) {
	// 确保目录存在
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	store := &FileStore{
		dataDir: dataDir,
		cache:   make(map[string]uint64),
	}

	// 加载现有数据到缓存
	if err := store.loadCache(); err != nil {
		return nil, fmt.Errorf("failed to load cache: %w", err)
	}

	return store, nil
}

// GetLastBlock 获取最后处理的区块号
func (s *FileStore) GetLastBlock(chain string) (uint64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// 先从缓存读取
	if blockNum, exists := s.cache[chain]; exists {
		return blockNum, nil
	}

	return 0, nil // 如果没有记录，返回 0
}

// SetLastBlock 设置最后处理的区块号（使用原子写入）
func (s *FileStore) SetLastBlock(chain string, blockNumber uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 更新缓存
	s.cache[chain] = blockNumber

	// 持久化到文件
	data := blockData{
		Chain:       chain,
		BlockNumber: blockNumber,
	}

	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal block data: %w", err)
	}

	filename := s.getFilename(chain)
	tmpFilename := filename + ".tmp"

	// 先写入临时文件
	if err := os.WriteFile(tmpFilename, jsonData, 0o644); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	// 原子性重命名（在大多数文件系统上是原子操作）
	if err := os.Rename(tmpFilename, filename); err != nil {
		os.Remove(tmpFilename) // 清理临时文件
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}

// Close 关闭存储（当前实现无需特殊清理）
func (s *FileStore) Close() error {
	return nil
}

// loadCache 从磁盘加载所有数据到缓存
func (s *FileStore) loadCache() error {
	entries, err := os.ReadDir(s.dataDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // 目录不存在是正常的
		}
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}

		filePath := filepath.Join(s.dataDir, entry.Name())
		data, err := os.ReadFile(filePath)
		if err != nil {
			continue // 跳过无法读取的文件
		}

		var bd blockData
		if err := json.Unmarshal(data, &bd); err != nil {
			continue // 跳过无效的 JSON
		}

		s.cache[bd.Chain] = bd.BlockNumber
	}

	return nil
}

// getFilename 获取链对应的文件名
func (s *FileStore) getFilename(chain string) string {
	return filepath.Join(s.dataDir, fmt.Sprintf("%s.json", chain))
}
