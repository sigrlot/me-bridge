package main

import (
	"context"
	"fmt"
	"time"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/evmos/ethermint/crypto/ethsecp256k1"
	"github.com/st-chain/me-bridge/common"

	gravitypes "github.com/st-chain/me-hub/x/gravity/types"
)

// MeToBscTransactionExample 演示从 ME 链发送代币到 BSC 链
func MeToBscTransactionExample() error {
	// ME 链配置
	rpcURL := "118.175.0.230:9090"
	chainID := "me-chain"

	privateKeyHex := "dbcbc6b4ebfe5c6020628b4bc8f166fb5bd010e9b9998522216e27c4d42a52f8"
	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return fmt.Errorf("failed to parse private key: %w", err)
	}

	// 从以太坊私钥转换为 Cosmos 私钥
	privKeyBytes := crypto.FromECDSA(privateKey)
	cosmosPrivKey := &ethsecp256k1.PrivKey{Key: privKeyBytes}
	cosmosPubKey := cosmosPrivKey.PubKey()

	// 设置地址前缀为 "me"
	config := cosmostypes.GetConfig()
	config.SetBech32PrefixForAccount("me", "mepub")
	config.SetBech32PrefixForValidator("mevaloper", "mevaloperpub")
	config.SetBech32PrefixForConsensusNode("mevalcons", "mevalconspub")

	// 获取发送者地址
	senderAddr := cosmostypes.AccAddress(cosmosPubKey.Address())

	// 目标 BSC 地址
	destAddr := "0x48E57fb8b0F909Ed8eFbb3c756117627dA602eC9"

	// 转账金额和手续费
	// 代币格式：gravity + ERC20合约地址
	amount := cosmostypes.NewCoin("usdt", cosmostypes.NewInt(5000))   // 1 USDT (6 decimals)
	bridgeFee := cosmostypes.NewCoin("usdt", cosmostypes.NewInt(200)) // 0.1 USDT 作为桥接费
	chainName := "bsc"

	fmt.Printf("=== ME to BSC Transaction Example ===\n\n")
	fmt.Printf("ME Chain Configuration:\n")
	fmt.Printf("  RPC URL:      %s\n", rpcURL)
	fmt.Printf("  Chain ID:     %s\n", chainID)
	fmt.Printf("  Sender:       %s\n", senderAddr.String())
	fmt.Printf("  Destination:  %s\n", destAddr)
	fmt.Printf("  Amount:       %s\n", amount.String())
	fmt.Printf("  Bridge Fee:   %s\n", bridgeFee.String())
	fmt.Printf("  Chain Name:   %s\n\n", chainName)

	// 创建 gRPC 连接
	conn, err := common.NewGrpcClient(rpcURL, 30*time.Second)
	if err != nil {
		return fmt.Errorf("failed to create gRPC connection: %w", err)
	}
	defer conn.Close()

	// 创建客户端
	txClient := txtypes.NewServiceClient(conn)
	authClient := authtypes.NewQueryClient(conn)

	// 获取账户信息
	ctx := context.Background()
	accountResp, err := authClient.AccountInfo(ctx, &authtypes.QueryAccountInfoRequest{
		Address: senderAddr.String(),
	})
	if err != nil {
		return fmt.Errorf("failed to get account info: %w", err)
	}

	accountInfo := accountResp.Info
	if accountInfo == nil {
		return fmt.Errorf("account info is nil")
	}

	accountNumber := accountInfo.AccountNumber
	sequence := accountInfo.Sequence

	fmt.Printf("Account Information:\n")
	fmt.Printf("  Account Number: %d\n", accountNumber)
	fmt.Printf("  Sequence:       %d\n\n", sequence)

	// 先发送一笔普通转账（激活账户/测试连接）
	// fmt.Printf("Sending test bank transfer...\n")
	// err = sendBankTransfer(
	// 	txClient,
	// 	cosmosPrivKey,
	// 	senderAddr,
	// 	chainID,
	// 	accountNumber,
	// 	sequence,
	// )
	// if err != nil {
	// 	return fmt.Errorf("failed to send test bank transfer: %w", err)
	// }
	// sequence++
	// fmt.Printf("✓ Test bank transfer completed!\n\n")

	// 构建 MsgSendToExternal 消息
	msg := &gravitypes.MsgSendToExternal{
		Sender:    senderAddr.String(),
		Dest:      destAddr,
		Amount:    amount,
		BridgeFee: bridgeFee,
		ChainName: chainName,
	}

	// 使用 BuildTxEth 构建交易
	txRaw, err := BuildTxEth(
		chainID,
		sequence,
		accountNumber,
		cosmosPrivKey,
		"",     // gasPrice 不需要
		200000, // gasLimit
		[]cosmostypes.Msg{msg},
	)
	if err != nil {
		return fmt.Errorf("failed to build transaction: %w", err)
	}

	// 编码交易
	txBytes, err := txRaw.Marshal()
	if err != nil {
		return fmt.Errorf("failed to marshal transaction: %w", err)
	}

	fmt.Printf("Transaction built successfully\n")
	fmt.Printf("  TX Bytes Length: %d\n\n", len(txBytes))

	// 广播交易
	fmt.Printf("Broadcasting transaction...\n")
	broadcastResp, err := txClient.BroadcastTx(ctx, &txtypes.BroadcastTxRequest{
		TxBytes: txBytes,
		Mode:    txtypes.BroadcastMode_BROADCAST_MODE_SYNC,
	})
	if err != nil {
		return fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	if broadcastResp.TxResponse.Code != 0 {
		return fmt.Errorf("transaction failed with code %d: %s",
			broadcastResp.TxResponse.Code,
			broadcastResp.TxResponse.RawLog)
	}

	txHash := broadcastResp.TxResponse.TxHash
	fmt.Printf("✓ Transaction broadcast successfully!\n")
	fmt.Printf("  TX Hash: %s\n\n", txHash)

	// 等待交易确认
	fmt.Printf("Waiting for transaction confirmation...\n")
	err = waitForTxConfirmation(txClient, txHash, 2*time.Minute)
	if err != nil {
		return fmt.Errorf("failed to confirm transaction: %w", err)
	}

	// 获取交易详情
	txResp, err := txClient.GetTx(ctx, &txtypes.GetTxRequest{
		Hash: txHash,
	})
	if err != nil {
		return fmt.Errorf("failed to get transaction details: %w", err)
	}

	fmt.Printf("\n✓ Transaction confirmed!\n")
	fmt.Printf("  Block Height: %d\n", txResp.TxResponse.Height)
	fmt.Printf("  Gas Used:     %d\n", txResp.TxResponse.GasUsed)
	fmt.Printf("  Gas Wanted:   %d\n", txResp.TxResponse.GasWanted)

	if len(txResp.TxResponse.Events) > 0 {
		fmt.Printf("\nEmitted Events:\n")
		for i, event := range txResp.TxResponse.Events {
			fmt.Printf("  Event %d: %s\n", i+1, event.Type)
			for _, attr := range event.Attributes {
				fmt.Printf("    %s: %s\n", attr.Key, attr.Value)
			}
		}
	}

	return nil
}

// sendBankTransfer 发送普通银行转账（给自己转账用于激活账户）
func sendBankTransfer(
	txClient txtypes.ServiceClient,
	privKey *ethsecp256k1.PrivKey,
	senderAddr cosmostypes.AccAddress,
	chainID string,
	accountNumber uint64,
	sequence uint64,
) error {
	// 构建转账消息（给自己转 1 umec）
	msg := &banktypes.MsgSend{
		FromAddress: senderAddr.String(),
		ToAddress:   senderAddr.String(),
		Amount:      cosmostypes.NewCoins(cosmostypes.NewCoin("umec", cosmostypes.NewInt(1))),
	}

	// 使用 BuildTxEth 构建交易
	txRaw, err := BuildTxEth(
		chainID,
		sequence,
		accountNumber,
		privKey,
		"",     // gasPrice 不需要
		200000, // gasLimit
		[]cosmostypes.Msg{msg},
	)
	if err != nil {
		return fmt.Errorf("failed to build bank transfer tx: %w", err)
	}

	// 编码交易
	txBytes, err := txRaw.Marshal()
	if err != nil {
		return fmt.Errorf("failed to marshal bank transfer tx: %w", err)
	}

	// 广播交易
	ctx := context.Background()
	broadcastResp, err := txClient.BroadcastTx(ctx, &txtypes.BroadcastTxRequest{
		TxBytes: txBytes,
		Mode:    txtypes.BroadcastMode_BROADCAST_MODE_SYNC,
	})
	if err != nil {
		return fmt.Errorf("failed to broadcast bank transfer: %w", err)
	}

	if broadcastResp.TxResponse.Code != 0 {
		return fmt.Errorf("bank transfer failed with code %d: %s",
			broadcastResp.TxResponse.Code,
			broadcastResp.TxResponse.RawLog)
	}

	txHash := broadcastResp.TxResponse.TxHash
	fmt.Printf("  Bank transfer TX Hash: %s\n", txHash)

	// 等待交易确认
	err = waitForTxConfirmation(txClient, txHash, 1*time.Minute)
	if err != nil {
		return fmt.Errorf("failed to confirm bank transfer: %w", err)
	}

	fmt.Printf("  Bank transfer confirmed\n")
	return nil
}

// waitForTxConfirmation 等待交易确认
func waitForTxConfirmation(txClient txtypes.ServiceClient, txHash string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for transaction confirmation")
		case <-ticker.C:
			resp, err := txClient.GetTx(context.Background(), &txtypes.GetTxRequest{
				Hash: txHash,
			})
			if err == nil && resp.TxResponse != nil {
				if resp.TxResponse.Code != 0 {
					return fmt.Errorf("transaction failed: %s", resp.TxResponse.RawLog)
				}
				return nil
			}
			// 继续等待
		}
	}
}
