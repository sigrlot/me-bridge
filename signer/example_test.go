package signer_test

import (
	"context"
	"fmt"

	"github.com/st-chain/me-bridge/signer/ipc"
)

// Example 演示 IPC 签名器使用
func Example() {
	// 创建 IPC 客户端（同时支持多链）
	client, err := ipc.NewClient("/tmp/signer.sock")
	if err != nil {
		panic(fmt.Sprintf("Failed to create IPC client: %v", err))
	}
	defer client.Close()

	ctx := context.Background()

	// 作为 ETH 签名器使用
	fmt.Printf("ETH Address: %s\n", client.EthAddress().Hex())
	ethData := []byte("eth data")
	ethSig, _ := client.SignEthData(ctx, ethData)
	fmt.Printf("ETH signature length: %d\n", len(ethSig))

	// 作为 Tron 签名器使用
	fmt.Printf("Tron Address: %s\n", client.TronAddress().String())
	tronData := []byte("tron data")
	tronSig, _ := client.SignTronData(ctx, tronData)
	fmt.Printf("Tron signature length: %d\n", len(tronSig))

	// 作为 Cosmos 签名器使用
	fmt.Printf("Cosmos Address: %s\n", client.CosmosAddress().String())
	cosmosData := []byte("cosmos data")
	cosmosSig, _ := client.SignCosmosData(ctx, cosmosData)
	fmt.Printf("Cosmos signature length: %d\n", len(cosmosSig))

	// 作为 Coseth 签名器使用
	fmt.Printf("Coseth Address: %s\n", client.CosethAddress().String())
	
}
