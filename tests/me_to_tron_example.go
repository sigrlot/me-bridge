package main

import (
	"fmt"
	"time"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/st-chain/me-bridge/chain/meta"
	"github.com/st-chain/me-bridge/signer/key"

	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// MeToTronTransactionExample 演示从 ME 链发送代币到 TRON 链
func MeToTronTransactionExample() error {
	// 创建客户端
	bridgeInfo := &meta.BridgeInfo{
		GravityId:      "tron-me-chain",
		RemoteNetwork:  "tron",
		RemoteChainID:  "2494104990",
		RemoteContract: "TCd9yAQcL4HBp25wneYac7AH7zAbpH5iXy",
	}
	client := meta.NewClient(bridgeInfo, "meta", "meta", "me-chain", "118.175.0.230:9090", "http://118.175.0.230:26657", 30*time.Second)
	if err := client.Init(); err != nil {
		return fmt.Errorf("failed to initialize client: %w", err)
	}
	defer client.Close()

	// 创建签名器
	privateKeyHex := "dbcbc6b4ebfe5c6020628b4bc8f166fb5bd010e9b9998522216e27c4d42a52f8"
	signer, err := key.NewECDSASigner(privateKeyHex)
	if err != nil {
		fmt.Printf("❌ Failed to create signer: %v\n", err)
		return err
	}
	address := signer.CosethAddress().String()
	destAddr := "TGceajZv7QK4XLf7hsmud5iqzCv2aNdWVB"

	// 获取账户信息
	accountResp, err := client.GetAccountInfo(address)
	if err != nil {
		return fmt.Errorf("failed to get account info: %w", err)
	}
	accountNumber := accountResp.GetAccountNumber()
	sequence := accountResp.GetSequence()

	// 构建 MsgSendToExternal 消息
	amount := cosmostypes.NewCoin("usdt", cosmostypes.NewInt(200000))   // 0.2 USDT (6 decimals)
	bridgeFee := cosmostypes.NewCoin("usdt", cosmostypes.NewInt(10000)) // 0.01 USDT 作为桥接费
	chainName := "tron"
	msg := &gravitypes.MsgSendToExternal{
		Sender:    address,
		Dest:      destAddr,
		Amount:    amount,
		BridgeFee: bridgeFee,
		ChainName: chainName,
	}

	// 打印交易信息
	fmt.Printf("\n\n=== ME to TRON Transaction Example ===\n\n")
	fmt.Printf("  Sender:       %s\n", address)
	fmt.Printf("  Destination:  %s\n", destAddr)
	fmt.Printf("  Amount:       %s\n", amount.String())
	fmt.Printf("  Bridge Fee:   %s\n", bridgeFee.String())
	fmt.Printf("  Chain Name:   %s\n\n", chainName)

	// 构建交易
	signDoc, err := client.BuildTx(
		signer.CosethPubKey(),
		accountNumber,
		sequence,
		[]cosmostypes.Msg{msg},
	)
	if err != nil {
		return fmt.Errorf("failed to build transaction: %w", err)
	}

	// 发送交易
	txHash, err := client.SendTx(signDoc, signer)
	if err != nil {
		return fmt.Errorf("failed to send transaction: %w", err)
	}
	fmt.Printf("✓ Transaction sent successfully!\n")
	fmt.Printf("  TX Hash: %s\n\n", txHash)

	// 等待交易确认
	txResponse, err := client.WaitTransactionResponse(txHash, 30*time.Second)
	if err != nil {
		return fmt.Errorf("failed to wait for transaction response: %w", err)
	}
	if txResponse.Code != 0 {
		return fmt.Errorf("transaction failed with code %d: %s",
			txResponse.Code,
			txResponse.RawLog,
		)
	}

	// 打印交易结果信息
	fmt.Printf("\n✓ Transaction confirmed!\n")
	fmt.Printf("  Block Height: %d\n", txResponse.Height)
	fmt.Printf("  Gas Used:     %d\n", txResponse.GasUsed)
	fmt.Printf("  Gas Wanted:   %d\n", txResponse.GasWanted)

	return nil
}
