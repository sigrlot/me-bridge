package main

import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/st-chain/me-bridge/chain/bsc"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
)

// BscToMeTransactionExample 完整的 sendToMe 交易发送示例
func BscToMeTransactionExample() error {
	// BSC Testnet 配置
	chainID := big.NewInt(97)
	// rpcURL := "https://bsc-prebsc-dataseed.bnbchain.org"
	rpcURL := "https://bsc-testnet.infura.io/v3/b0524a759d124871aa62a4c47edec356"

	fromKey := "dbcbc6b4ebfe5c6020628b4bc8f166fb5bd010e9b9998522216e27c4d42a52f8"
	privateKey, err := crypto.HexToECDSA(fromKey)
	if err != nil {
		return fmt.Errorf("failed to parse private key: %w", err)
	}
	fromAddr := crypto.PubkeyToAddress(privateKey.PublicKey)
	toAddr, err := cosmostypes.GetFromBech32("me16rqwncg802dyh5q927cqpu956xrn92289g0jg9", "me")
	if err != nil {
		return fmt.Errorf("failed to parse to address: %w", err)
	}

	tokenContractAddr := common.HexToAddress("0xB9cdEc4F2938Bd0447ffE65fDba30f987D77D85e")  // ERC20 代币合约
	bridgeContractAddr := common.HexToAddress("0xd32a3447B0960978C1C583ccE2687d95F05e65db") // 桥接合约

	// 连接到 BSC 节点
	client, err := ethclient.Dial(rpcURL)
	if err != nil {
		return fmt.Errorf("failed to connect to BSC node: %w", err)
	}
	defer client.Close()

	fmt.Printf("  Connected to BSC Testnet\n")
	fmt.Printf("  Chain ID: %s\n", chainID.String())
	fmt.Printf("  RPC: %s\n", rpcURL)

	// 获取最新区块
	header, err := client.HeaderByNumber(context.Background(), nil)
	if err != nil {
		return fmt.Errorf("failed to get latest block: %w", err)
	}
	fmt.Printf("  Latest Block: %d\n\n", header.Number.Uint64())

	// 检查余额
	balance, err := client.BalanceAt(context.Background(), fromAddr, nil)
	if err != nil {
		return fmt.Errorf("failed to get balance: %w", err)
	}

	balanceBNB := new(big.Float).Quo(
		new(big.Float).SetInt(balance),
		new(big.Float).SetInt(big.NewInt(1e18)),
	)
	fmt.Printf("Account: %s\n", fromAddr.Hex())
	fmt.Printf("Balance: %s BNB\n\n", balanceBNB.String())

	minBalance := big.NewInt(100000000000000000) // 0.1 BNB
	if balance.Cmp(minBalance) < 0 {
		return fmt.Errorf("insufficient BNB balance: have %s, need at least %s",
			balance.String(), minBalance.String())
	}

	// Step 1: Approve
	fmt.Printf("=== Step 1: Approve Token ===\n")
	err = approveToken(client, chainID, privateKey, fromAddr, tokenContractAddr, bridgeContractAddr)
	if err != nil {
		return fmt.Errorf("approve failed: %w", err)
	}

	// Step 2: SendToMe
	fmt.Printf("=== Step 2: Send To ME ===\n")
	amount := big.NewInt(1000000) // 1 USDT
	err = sendToMe(client, chainID, privateKey, fromAddr, tokenContractAddr, bridgeContractAddr, toAddr, amount)
	if err != nil {
		return fmt.Errorf("sendToMe failed: %w", err)
	}

	return nil
}

// approveToken 授权桥接合约使用 ERC20 代币
func approveToken(
	client *ethclient.Client,
	chainID *big.Int,
	privateKey *ecdsa.PrivateKey,
	fromAddress common.Address,
	tokenContractAddr common.Address,
	spenderAddr common.Address,
) error {
	fmt.Printf("Token Contract: %s\n", tokenContractAddr.Hex())
	fmt.Printf("Spender:        %s\n", spenderAddr.Hex())
	fmt.Printf("From Address:   %s\n\n", fromAddress.Hex())

	// ERC20 approve 函数的 ABI
	erc20ABI := `[{"constant":false,"inputs":[{"name":"spender","type":"address"},{"name":"amount","type":"uint256"}],"name":"approve","outputs":[{"name":"","type":"bool"}],"type":"function"}]`
	parsedERC20ABI, err := abi.JSON(strings.NewReader(erc20ABI))
	if err != nil {
		return fmt.Errorf("failed to parse ERC20 ABI: %w", err)
	}

	// 编码 approve 调用 - 授权最大额度
	maxApproval := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1)) // 2^256 - 1
	approveData, err := parsedERC20ABI.Pack("approve", spenderAddr, maxApproval)
	if err != nil {
		return fmt.Errorf("failed to encode approve call: %w", err)
	}

	// 获取当前 nonce
	nonce, err := client.PendingNonceAt(context.Background(), fromAddress)
	if err != nil {
		return fmt.Errorf("failed to get nonce: %w", err)
	}

	// 获取 gas price
	gasPrice, err := client.SuggestGasPrice(context.Background())
	if err != nil {
		return fmt.Errorf("failed to get gas price: %w", err)
	}

	// 估算 approve 的 gas
	approveGasEstimate, err := client.EstimateGas(context.Background(), ethereum.CallMsg{
		From: fromAddress,
		To:   &tokenContractAddr,
		Data: approveData,
	})
	if err != nil {
		return fmt.Errorf("failed to estimate gas for approve: %w", err)
	}
	approveGasLimit := approveGasEstimate * 120 / 100 // 增加 20% 安全边际

	fmt.Printf("Amount:      Unlimited (2^256-1)\n")
	fmt.Printf("Nonce:       %d\n", nonce)
	fmt.Printf("Gas Limit:   %d\n", approveGasLimit)
	fmt.Printf("Gas Price:   %s wei\n\n", gasPrice.String())

	// 创建 approve 交易
	approveTx := types.NewTransaction(
		nonce,
		tokenContractAddr,
		big.NewInt(0),
		approveGasLimit,
		gasPrice,
		approveData,
	)

	// 签名 approve 交易
	signer := types.NewEIP155Signer(chainID)
	signedApproveTx, err := types.SignTx(approveTx, signer, privateKey)
	if err != nil {
		return fmt.Errorf("failed to sign approve transaction: %w", err)
	}
	fmt.Printf("Approve TX Hash: %s\n", signedApproveTx.Hash().Hex())

	// 发送 approve 交易
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	err = client.SendTransaction(ctx, signedApproveTx)
	if err != nil {
		return fmt.Errorf("failed to send approve transaction: %w", err)
	}

	fmt.Printf("✓ Approve transaction sent!\n\n")

	// 等待 approve 交易确认
	fmt.Printf("Waiting for approve confirmation...\n")
	approveReceipt, err := waitForReceipt(client, signedApproveTx.Hash(), 2*time.Minute)
	if err != nil {
		return fmt.Errorf("failed to get approve receipt: %w", err)
	}

	if approveReceipt.Status != types.ReceiptStatusSuccessful {
		return fmt.Errorf("approve transaction failed")
	}

	fmt.Printf("✓ Approve confirmed at block %d\n", approveReceipt.BlockNumber.Uint64())
	fmt.Printf("  Gas Used: %d\n", approveReceipt.GasUsed)

	return nil
}

// sendToMe 发送跨链交易到 ME 链
func sendToMe(
	client *ethclient.Client,
	chainID *big.Int,
	privateKey *ecdsa.PrivateKey,
	fromAddress common.Address,
	tokenContractAddr common.Address,
	bridgeContractAddr common.Address,
	toAddr []byte,
	amount *big.Int,
) error {
	// 检查代币余额和授权
	tokenBalance, err := getTokenBalance(client, tokenContractAddr, fromAddress)
	if err != nil {
		fmt.Printf("⚠️  Warning: failed to check token balance: %v\n", err)
		fmt.Printf("   This might mean the address is not a valid ERC20 token\n\n")
	} else {
		tokenBalanceFloat := new(big.Float).Quo(
			new(big.Float).SetInt(tokenBalance),
			new(big.Float).SetInt(big.NewInt(1e18)),
		)
		fmt.Printf("Account: %s\n", fromAddress.Hex())
		fmt.Printf("Token Balance: %s (%s tokens)\n", tokenBalance.String(), tokenBalanceFloat.String())
	}

	allowance, err := getTokenAllowance(client, tokenContractAddr, fromAddress, bridgeContractAddr)
	if err != nil {
		fmt.Printf("⚠️  Warning: failed to check allowance: %v\n\n", err)
	} else {
		fmt.Printf("Allowance:     %s\n\n", allowance.String())
	}

	// 检查余额是否足够
	if tokenBalance != nil && tokenBalance.Cmp(amount) < 0 {
		return fmt.Errorf("insufficient token balance: have %s, need %s", tokenBalance.String(), amount.String())
	}

	// 编码 sendToMe 函数调用
	contractABI := bsc.DefaultContractABI
	var destination [32]byte
	copy(destination[12:], toAddr)

	data, err := contractABI.Pack("sendToMe", tokenContractAddr, destination, amount)
	if err != nil {
		return fmt.Errorf("failed to encode sendToMe call: %w", err)
	}

	// 获取交易参数
	nonce, err := client.PendingNonceAt(context.Background(), fromAddress)
	if err != nil {
		return fmt.Errorf("failed to get nonce: %w", err)
	}

	gasPrice, err := client.SuggestGasPrice(context.Background())
	if err != nil {
		return fmt.Errorf("failed to get gas price: %w", err)
	}

	estimatedGas, err := client.EstimateGas(context.Background(), ethereum.CallMsg{
		From: fromAddress,
		To:   &bridgeContractAddr,
		Data: data,
	})
	if err != nil {
		return fmt.Errorf("failed to estimate gas: %w", err)
	}

	// 增加 20% 作为安全边际
	gasLimit := estimatedGas * 120 / 100

	fmt.Printf("=== Transaction Parameters ===\n")
	fmt.Printf("From:        %s\n", fromAddress.Hex())
	fmt.Printf("To Contract: %s\n", bridgeContractAddr.Hex())
	fmt.Printf("Token:       %s\n", tokenContractAddr.Hex())
	fmt.Printf("Destination: 0x%x\n", toAddr)
	fmt.Printf("Amount:      %s\n", amount.String())
	fmt.Printf("Nonce:       %d\n", nonce)
	fmt.Printf("Gas Limit:   %d\n", gasLimit)
	fmt.Printf("Gas Price:   %s wei (%s Gwei)\n",
		gasPrice.String(),
		new(big.Float).Quo(new(big.Float).SetInt(gasPrice), big.NewFloat(1e9)).String())

	txCost := new(big.Int).Mul(gasPrice, big.NewInt(int64(gasLimit)))
	txCostBNB := new(big.Float).Quo(new(big.Float).SetInt(txCost), big.NewFloat(1e18))
	fmt.Printf("Est. Cost:   %s BNB\n\n", txCostBNB.String())

	// 创建 sendToMe 交易
	tx := types.NewTransaction(
		nonce,
		bridgeContractAddr,
		big.NewInt(0), // value = 0 for token transfer
		gasLimit,
		gasPrice,
		data,
	)

	// 签名 sendToMe 交易
	signer := types.NewEIP155Signer(chainID)
	signedTx, err := types.SignTx(tx, signer, privateKey)
	if err != nil {
		return fmt.Errorf("failed to sign transaction: %w", err)
	}

	fmt.Printf("Transaction Hash: %s\n\n", signedTx.Hash().Hex())

	// 发送 sendToMe 交易
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return fmt.Errorf("failed to send transaction: %w", err)
	}

	fmt.Printf("✓ Transaction sent successfully!\n")
	fmt.Printf("  Hash: %s\n\n", signedTx.Hash().Hex())

	// 等待交易确认
	fmt.Printf("Waiting for transaction confirmation...\n")
	receipt, err := waitForReceipt(client, signedTx.Hash(), 2*time.Minute)
	if err != nil {
		return fmt.Errorf("failed to get transaction receipt: %w", err)
	}

	// 检查交易状态
	if receipt.Status == types.ReceiptStatusSuccessful {
		fmt.Printf("\n✓ Transaction confirmed!\n")
		fmt.Printf("  Block Number: %d\n", receipt.BlockNumber.Uint64())
		fmt.Printf("  Gas Used:     %d\n", receipt.GasUsed)
		fmt.Printf("  Status:       Success\n")

		// 打印事件日志
		if len(receipt.Logs) > 0 {
			fmt.Printf("\nEmitted Events:\n")
			for i, log := range receipt.Logs {
				fmt.Printf("  Event %d:\n", i+1)
				fmt.Printf("    Address: %s\n", log.Address.Hex())
				fmt.Printf("    Topics:  %d\n", len(log.Topics))
				if len(log.Topics) > 0 {
					fmt.Printf("    Topic 0: %s\n", log.Topics[0].Hex())
				}
			}
		}
	} else {
		fmt.Printf("\n✗ Transaction failed!\n")
		fmt.Printf("  Block Number: %d\n", receipt.BlockNumber.Uint64())
		fmt.Printf("  Gas Used:     %d\n", receipt.GasUsed)
		fmt.Printf("  Status:       Failed\n")
		return fmt.Errorf("transaction execution failed")
	}

	return nil
}

// getTokenBalance 获取 ERC20 代币余额
func getTokenBalance(client *ethclient.Client, tokenAddr common.Address, owner common.Address) (*big.Int, error) {
	// ERC20 balanceOf 函数的 ABI
	erc20ABI := `[{"constant":true,"inputs":[{"name":"owner","type":"address"}],"name":"balanceOf","outputs":[{"name":"","type":"uint256"}],"type":"function"}]`
	parsedABI, err := abi.JSON(strings.NewReader(erc20ABI))
	if err != nil {
		return nil, fmt.Errorf("failed to parse ERC20 ABI: %w", err)
	}

	// 编码 balanceOf 调用
	data, err := parsedABI.Pack("balanceOf", owner)
	if err != nil {
		return nil, fmt.Errorf("failed to encode balanceOf call: %w", err)
	}

	// 调用合约
	result, err := client.CallContract(context.Background(), ethereum.CallMsg{
		To:   &tokenAddr,
		Data: data,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to call balanceOf: %w", err)
	}

	// 解码结果
	balance := new(big.Int)
	err = parsedABI.UnpackIntoInterface(&balance, "balanceOf", result)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack balanceOf result: %w", err)
	}

	return balance, nil
}

// getTokenAllowance 获取 ERC20 代币授权额度
func getTokenAllowance(client *ethclient.Client, tokenAddr common.Address, owner common.Address, spender common.Address) (*big.Int, error) {
	// ERC20 allowance 函数的 ABI
	erc20ABI := `[{"constant":true,"inputs":[{"name":"owner","type":"address"},{"name":"spender","type":"address"}],"name":"allowance","outputs":[{"name":"","type":"uint256"}],"type":"function"}]`
	parsedABI, err := abi.JSON(strings.NewReader(erc20ABI))
	if err != nil {
		return nil, fmt.Errorf("failed to parse ERC20 ABI: %w", err)
	}

	// 编码 allowance 调用
	data, err := parsedABI.Pack("allowance", owner, spender)
	if err != nil {
		return nil, fmt.Errorf("failed to encode allowance call: %w", err)
	}

	// 调用合约
	result, err := client.CallContract(context.Background(), ethereum.CallMsg{
		To:   &tokenAddr,
		Data: data,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to call allowance: %w", err)
	}

	// 解码结果
	allowance := new(big.Int)
	err = parsedABI.UnpackIntoInterface(&allowance, "allowance", result)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack allowance result: %w", err)
	}

	return allowance, nil
}

// waitForReceipt 等待交易收据
func waitForReceipt(client *ethclient.Client, txHash common.Hash, timeout time.Duration) (*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("timeout waiting for transaction receipt")
		case <-ticker.C:
			receipt, err := client.TransactionReceipt(context.Background(), txHash)
			if err == nil {
				return receipt, nil
			}
			// 继续等待
		}
	}
}
