package ipc

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/st-chain/me-bridge/signer/key"
)

// TestIPCSignerService 测试 IPC 签名服务的基本功能
func TestIPCSignerService(t *testing.T) {
	// 创建测试用的临时 socket 路径
	socketPath := "/tmp/test_signer_" + time.Now().Format("20060102150405") + ".sock"
	defer os.Remove(socketPath)

	// 创建测试用的 ECDSA 签名器
	testPrivateKey := "1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"
	signer, err := key.NewECDSASigner(testPrivateKey)
	if err != nil {
		t.Fatalf("Failed to create ECDSA signer: %v", err)
	}
	defer signer.Close()

	// 创建并启动 IPC 服务器
	server, err := NewServer(socketPath, signer)
	if err != nil {
		t.Fatalf("Failed to create IPC server: %v", err)
	}
	defer server.Stop()

	if err := server.Start(); err != nil {
		t.Fatalf("Failed to start IPC server: %v", err)
	}

	// 等待服务器启动
	time.Sleep(100 * time.Millisecond)

	// 创建 IPC 客户端
	client, err := NewClient(socketPath)
	if err != nil {
		t.Fatalf("Failed to create IPC client: %v", err)
	}
	defer client.Close()

	// 测试通用签名
	t.Run("SignData", func(t *testing.T) {
		data := []byte("test data to sign")
		signature, err := client.SignData(context.Background(), data)
		if err != nil {
			t.Errorf("SignData failed: %v", err)
		}
		if len(signature) != 64 {
			t.Errorf("Expected signature length 64, got %d", len(signature))
		}
	})

	// 测试获取以太坊地址
	t.Run("EthAddress", func(t *testing.T) {
		addr := client.EthAddress()
		if addr.Hex() == "0x0000000000000000000000000000000000000000" {
			t.Error("Got zero address")
		}

		// 验证与本地签名器地址一致
		expectedAddr := signer.EthAddress()
		if addr.Hex() != expectedAddr.Hex() {
			t.Errorf("Address mismatch: got %s, expected %s", addr.Hex(), expectedAddr.Hex())
		}
	})

	// 测试获取以太坊公钥
	t.Run("EthPublicKey", func(t *testing.T) {
		pubKey := client.EthPublicKey()
		if len(pubKey) == 0 {
			t.Error("Got empty public key")
		}

		// 验证与本地签名器公钥一致
		expectedPubKey := signer.EthPublicKey()
		if len(pubKey) != len(expectedPubKey) {
			t.Errorf("Public key length mismatch: got %d, expected %d", len(pubKey), len(expectedPubKey))
		}
	})

	// 测试获取 Tron 地址
	t.Run("TronAddress", func(t *testing.T) {
		addr := client.TronAddress()
		if addr.String() == "" {
			t.Error("Got empty Tron address")
		}

		// 验证与本地签名器地址一致
		expectedAddr := signer.TronAddress()
		if addr.String() != expectedAddr.String() {
			t.Errorf("Tron address mismatch: got %s, expected %s", addr.String(), expectedAddr.String())
		}
	})

	// 测试签名以太坊数据
	t.Run("SignEthData", func(t *testing.T) {
		data := []byte("ethereum data to sign")
		signature, err := client.SignEthData(context.Background(), data)
		if err != nil {
			t.Errorf("SignEthData failed: %v", err)
		}
		if len(signature) != 65 {
			t.Errorf("Expected Ethereum signature length 65, got %d", len(signature))
		}
	})

	// 测试签名 Tron 数据
	t.Run("SignTronData", func(t *testing.T) {
		data := []byte("tron data to sign")
		signature, err := client.SignTronData(context.Background(), data)
		if err != nil {
			t.Errorf("SignTronData failed: %v", err)
		}
		if len(signature) != 65 {
			t.Errorf("Expected Tron signature length 65, got %d", len(signature))
		}
	})
}
