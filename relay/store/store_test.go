package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileStore(t *testing.T) {
	// 创建临时目录
	tmpDir := t.TempDir()

	// 创建 store
	store, err := NewFileStore(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer store.Close()

	// 测试初始状态
	block, err := store.GetLastBlock("bsc")
	if err != nil {
		t.Errorf("GetLastBlock failed: %v", err)
	}
	if block != 0 {
		t.Errorf("Expected block 0, got %d", block)
	}

	// 测试设置区块
	err = store.SetLastBlock("bsc", 12345)
	if err != nil {
		t.Errorf("SetLastBlock failed: %v", err)
	}

	// 测试读取区块
	block, err = store.GetLastBlock("bsc")
	if err != nil {
		t.Errorf("GetLastBlock failed: %v", err)
	}
	if block != 12345 {
		t.Errorf("Expected block 12345, got %d", block)
	}

	// 测试更新区块
	err = store.SetLastBlock("bsc", 67890)
	if err != nil {
		t.Errorf("SetLastBlock failed: %v", err)
	}

	block, err = store.GetLastBlock("bsc")
	if err != nil {
		t.Errorf("GetLastBlock failed: %v", err)
	}
	if block != 67890 {
		t.Errorf("Expected block 67890, got %d", block)
	}
}

func TestFileStore_MultipleChains(t *testing.T) {
	tmpDir := t.TempDir()

	store, err := NewFileStore(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer store.Close()

	// 设置多个链的区块
	chains := map[string]uint64{
		"bsc":  12345,
		"tron": 67890,
		"eth":  99999,
	}

	for chain, blockNum := range chains {
		if err := store.SetLastBlock(chain, blockNum); err != nil {
			t.Errorf("SetLastBlock failed for %s: %v", chain, err)
		}
	}

	// 验证每个链的区块
	for chain, expected := range chains {
		block, err := store.GetLastBlock(chain)
		if err != nil {
			t.Errorf("GetLastBlock failed for %s: %v", chain, err)
		}
		if block != expected {
			t.Errorf("Chain %s: expected block %d, got %d", chain, expected, block)
		}
	}
}

func TestFileStore_Persistence(t *testing.T) {
	tmpDir := t.TempDir()

	// 创建 store 并写入数据
	store1, err := NewFileStore(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}

	err = store1.SetLastBlock("bsc", 12345)
	if err != nil {
		t.Errorf("SetLastBlock failed: %v", err)
	}
	store1.Close()

	// 重新打开 store，验证数据持久化
	store2, err := NewFileStore(tmpDir)
	if err != nil {
		t.Fatalf("Failed to reopen store: %v", err)
	}
	defer store2.Close()

	block, err := store2.GetLastBlock("bsc")
	if err != nil {
		t.Errorf("GetLastBlock failed: %v", err)
	}
	if block != 12345 {
		t.Errorf("Expected block 12345 after reopening, got %d", block)
	}
}

func TestFileStore_AtomicWrite(t *testing.T) {
	tmpDir := t.TempDir()

	store, err := NewFileStore(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer store.Close()

	// 快速连续写入，测试原子性
	for i := uint64(1); i <= 100; i++ {
		err = store.SetLastBlock("bsc", i)
		if err != nil {
			t.Errorf("SetLastBlock failed at iteration %d: %v", i, err)
		}
	}

	// 验证最终值
	block, err := store.GetLastBlock("bsc")
	if err != nil {
		t.Errorf("GetLastBlock failed: %v", err)
	}
	if block != 100 {
		t.Errorf("Expected block 100, got %d", block)
	}

	// 验证没有临时文件残留
	files, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatalf("Failed to read dir: %v", err)
	}

	for _, file := range files {
		if filepath.Ext(file.Name()) == ".tmp" {
			t.Errorf("Found temporary file: %s", file.Name())
		}
	}
}
