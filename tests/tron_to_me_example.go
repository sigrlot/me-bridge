package main

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	cosmostypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/fbsobreira/gotron-sdk/pkg/address"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"

	"github.com/st-chain/me-bridge/chain/tron"
	"github.com/st-chain/me-bridge/common"
	"github.com/st-chain/me-bridge/signer/key"
)

const TRC20ABI = `[
	{
		"constant": true,
		"inputs": [{"name": "owner", "type": "address"}],
		"name": "balanceOf",
		"outputs": [{"name": "", "type": "uint256"}],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [
			{"name": "owner", "type": "address"},
			{"name": "spender", "type": "address"}
		],
		"name": "allowance",
		"outputs": [{"name": "", "type": "uint256"}],
		"type": "function"
	},
	{
		"constant": false,
		"inputs": [
			{"name": "spender", "type": "address"},
			{"name": "amount", "type": "uint256"}
		],
		"name": "approve",
		"outputs": [{"name": "", "type": "bool"}],
		"type": "function"
	}
]`

// TronToMeTransactionExample 演示从 Tron 链发送代币到 ME 链
func TronToMeTransactionExample() {
	// Tron Shasta 测试网配置
	usdtContractAddr := "TR3mAQTPjS3KUX54erC63w7CG2RGVRUCSX"   // USDT TRC20 合约地址
	bridgeContractAddr := "TCd9yAQcL4HBp25wneYac7AH7zAbpH5iXy" // 桥合约地址

	// 创建签名器
	privateKeyHex := "dbcbc6b4ebfe5c6020628b4bc8f166fb5bd010e9b9998522216e27c4d42a52f8"
	signer, err := key.NewECDSASigner(privateKeyHex)
	if err != nil {
		fmt.Printf("❌ Failed to create signer: %v\n", err)
		return
	}
	fromAddr := signer.TronAddress()
	amount := big.NewInt(1000000) // 1 USDT = 1,000,000 units
	toAddrBech32 := "me1frjhlw9slyy7mrhmk0r4vytkyldxqtkf326amv"
	toAddr, err := cosmostypes.GetFromBech32(toAddrBech32, "me")
	if err != nil {
		fmt.Printf("❌ Failed to parse ME address: %v\n", err)
		return
	}

	// 打印信息
	fmt.Printf("=== Tron to ME Bridge Transaction Example ===\n\n")
	fmt.Printf("Configuration:\n")
	fmt.Printf("  Network:        Tron Shasta Testnet\n")
	fmt.Printf("  USDT Contract:  %s\n", usdtContractAddr)
	fmt.Printf("  Bridge Contract: %s\n", bridgeContractAddr)
	fmt.Printf("  From Address:   %s\n", fromAddr.String())
	fmt.Printf("  Destination:    %s\n", toAddrBech32)
	fmt.Printf("  Amount:         %s USDT\n", types.ToBaseAmount(types.TokenUSDT, amount))

	// 创建 Tron 客户端
	client := tron.NewClient("tron", big.NewInt(2494104990), "grpc.shasta.trongrid.io:50051", bridgeContractAddr, 30*time.Second)
	if initErr := client.Init(); initErr != nil {
		fmt.Printf("❌ Failed to initialize client: %v\n", initErr)
		return
	}
	defer client.Close()

	// 检查账户余额
	fmt.Printf("=== Account Status Check ===\n")
	if err := checkTronAccountStatus(client, signer, usdtContractAddr, bridgeContractAddr, amount); err != nil {
		fmt.Printf("❌ Account status check failed: %v\n", err)
		return
	}

	// Step 1: 授权 USDT 给桥合约
	// fmt.Printf("\n=== Step 1: Approve USDT ===\n")
	// if err := approveTronToken(client, signer, usdtContractAddr, bridgeContractAddr, amount); err != nil {
	// 	fmt.Printf("❌ Token approval failed: %v\n", err)
	// 	return
	// }

	// Step 2: 调用 sendToMe
	fmt.Printf("\n=== Step 2: Execute SendToMe ===\n")
	if err := sendToMeFromTron(client, signer, usdtContractAddr, toAddr, amount); err != nil {
		fmt.Printf("❌ SendToMe transaction failed: %v\n", err)
		return
	}

	fmt.Printf("\n✅ Tron to ME bridge transaction completed successfully!\n")
}

// checkTronAccountStatus 检查账户状态
func checkTronAccountStatus(client *tron.Client, signer *key.ECDSASigner, tokenAddr, bridgeAddr string, amount *big.Int) error {
	fromAddr := signer.TronAddress()

	// 检查 TRX 余额（用于支付 gas）
	balance, err := client.GetBalance(fromAddr)
	if err != nil {
		return fmt.Errorf("failed to get TRX balance: %w", err)
	}

	balanceTRX := new(big.Float).Quo(new(big.Float).SetInt(balance), big.NewFloat(1e6))
	fmt.Printf("TRX Balance:    %s TRX\n", balanceTRX.String())

	minBalance := big.NewInt(100000000) // 100 TRX minimum
	if balance.Cmp(minBalance) < 0 {
		return fmt.Errorf("insufficient TRX balance: have %s, need at least %s", balance.String(), minBalance.String())
	}

	// 检查能量和带宽资源
	resource, err := client.GetAccountResource(fromAddr)
	if err != nil {
		fmt.Printf("⚠️  Warning: failed to get account resource: %v\n", err)
	} else {
		fmt.Printf("Energy:         %d (limit: %d)\n", resource.EnergyUsed, resource.EnergyLimit)
		fmt.Printf("Bandwidth:      %d (limit: %d)\n", resource.NetUsed, resource.NetLimit)
	}

	// 检查 USDT 余额
	tokenBalance, err := getTronTokenBalance(client, tokenAddr, fromAddr)
	if err != nil {
		return fmt.Errorf("failed to get USDT balance: %w", err)
	}

	fmt.Printf("USDT Balance:   %s USDT\n", types.ToBaseAmount(types.TokenUSDT, tokenBalance))

	if tokenBalance.Cmp(amount) < 0 {
		return fmt.Errorf("insufficient USDT balance: have %s, need %s", tokenBalance.String(), amount.String())
	}

	// 检查授权额度
	allowance, err := getTronTokenAllowance(client, tokenAddr, fromAddr, bridgeAddr)
	if err != nil {
		fmt.Printf("⚠️  Warning: failed to check allowance: %v\n", err)
	} else {
		fmt.Printf("Current Allowance: %s USDT\n", types.ToBaseAmount(types.TokenUSDT, allowance))
	}

	return nil
}

// getTronTokenBalance 获取 TRC20 代币余额
func getTronTokenBalance(client *tron.Client, tokenAddr string, owner address.Address) (*big.Int, error) {
	parsedABI, err := abi.JSON(strings.NewReader(TRC20ABI))
	if err != nil {
		return nil, fmt.Errorf("failed to parse TRC20 ABI: %w", err)
	}

	// 编码 balanceOf 调用
	data, err := parsedABI.Pack("balanceOf", common.BytesToAddress(owner.Bytes()))
	if err != nil {
		return nil, fmt.Errorf("failed to encode balanceOf call: %w", err)
	}

	// 调用合约
	contractAddr, err := address.Base58ToAddress(tokenAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse token contract address: %w", err)
	}

	result, err := client.TriggerConstantContract(owner, contractAddr, data)
	if err != nil {
		return nil, fmt.Errorf("failed to call balanceOf: %w", err)
	}

	if result.Result == nil || !result.Result.Result {
		return nil, fmt.Errorf("balanceOf call failed")
	}

	// 解析返回值
	values, err := parsedABI.Unpack("balanceOf", result.ConstantResult[0])
	if err != nil {
		return nil, fmt.Errorf("failed to unpack balanceOf result: %w", err)
	}

	balance, ok := values[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("invalid balance type returned")
	}

	return balance, nil
}

// getTronTokenAllowance 获取 TRC20 代币授权额度
func getTronTokenAllowance(client *tron.Client, tokenAddr string, owner address.Address, spender string) (*big.Int, error) {
	parsedABI, err := abi.JSON(strings.NewReader(TRC20ABI))
	if err != nil {
		return nil, fmt.Errorf("failed to parse TRC20 ABI: %w", err)
	}

	// 解析 spender 地址
	spenderAddr, err := address.Base58ToAddress(spender)
	if err != nil {
		return nil, fmt.Errorf("failed to parse spender address: %w", err)
	}

	// 编码 allowance 调用
	data, err := parsedABI.Pack("allowance",
		common.BytesToAddress(owner.Bytes()),
		common.BytesToAddress(spenderAddr.Bytes()))
	if err != nil {
		return nil, fmt.Errorf("failed to encode allowance call: %w", err)
	}

	// 调用合约
	contractAddr, err := address.Base58ToAddress(tokenAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse token contract address: %w", err)
	}

	result, err := client.TriggerConstantContract(owner, contractAddr, data)
	if err != nil {
		return nil, fmt.Errorf("failed to call allowance: %w", err)
	}

	if result.Result == nil || !result.Result.Result {
		return nil, fmt.Errorf("allowance call failed")
	}

	// 解析返回值
	values, err := parsedABI.Unpack("allowance", result.ConstantResult[0])
	if err != nil {
		return nil, fmt.Errorf("failed to unpack allowance result: %w", err)
	}

	allowance, ok := values[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("invalid allowance type returned")
	}

	return allowance, nil
}

// approveTronToken 授权代币给桥合约
func approveTronToken(client *tron.Client, signer *key.ECDSASigner, tokenAddr, spenderAddr string, amount *big.Int) error {
	fromAddr := signer.TronAddress()

	fmt.Printf("Token Contract: %s\n", tokenAddr)
	fmt.Printf("Spender:        %s\n", spenderAddr)
	fmt.Printf("From Address:   %s\n", fromAddr.String())
	fmt.Printf("Amount:         %s USDT\n\n", types.ToBaseAmount(types.TokenUSDT, amount))

	// 解析 TRC20 ABI
	parsedABI, err := abi.JSON(strings.NewReader(TRC20ABI))
	if err != nil {
		return fmt.Errorf("failed to parse TRC20 ABI: %w", err)
	}

	// 解析 spender 地址
	spenderAddress, err := address.Base58ToAddress(spenderAddr)
	if err != nil {
		return fmt.Errorf("failed to parse spender address: %w", err)
	}

	// 授权足够的金额（这里使用精确金额，生产环境可以考虑使用更大的数值）
	approvalAmount := new(big.Int).Mul(amount, big.NewInt(2)) // 授权2倍金额以备后用

	// 编码 approve 调用
	data, err := parsedABI.Pack("approve",
		common.BytesToAddress(spenderAddress.Bytes()),
		approvalAmount)
	if err != nil {
		return fmt.Errorf("failed to encode approve call: %w", err)
	}

	// 解析代币合约地址
	contractAddr, err := address.Base58ToAddress(tokenAddr)
	if err != nil {
		return fmt.Errorf("failed to parse token contract address: %w", err)
	}

	// 构建交易
	txExt, err := client.TriggerContract(fromAddr, contractAddr, data)
	if err != nil {
		return fmt.Errorf("failed to trigger approve contract: %w", err)
	}

	if txExt.Result == nil || !txExt.Result.Result {
		msg := "unknown error"
		if txExt.Result != nil {
			msg = string(txExt.Result.GetMessage())
		}
		return fmt.Errorf("approve transaction validation failed: %s", msg)
	}

	// 设置手续费限制
	if txExt.Transaction != nil && txExt.Transaction.RawData != nil {
		txExt.Transaction.RawData.FeeLimit = 50000000 // 50 TRX fee limit for approve
	}

	// 签名并发送交易
	txHash, err := client.SendTx(txExt, signer)
	if err != nil {
		return fmt.Errorf("failed to send approve transaction: %w", err)
	}

	fmt.Printf("✓ Approve transaction sent!\n")
	fmt.Printf("  Hash: %s\n", txHash)

	// 等待交易确认
	fmt.Printf("⏳ Waiting for approval confirmation...\n")
	txInfo, err := client.WaitTransactionInfo(txHash, 2*time.Minute)
	if err != nil {
		return fmt.Errorf("failed to get transaction info: %w", err)
	}

	// 检查交易结果
	if txInfo.Receipt == nil {
		return fmt.Errorf("transaction receipt is nil")
	}

	if txInfo.Receipt.Result != 0 { // SUCCESS = 0
		return fmt.Errorf("approve transaction failed with result: %d", txInfo.Receipt.Result)
	}

	fmt.Printf("✓ Approve transaction confirmed!\n")
	fmt.Printf("  Block: %d\n", txInfo.BlockNumber)
	fmt.Printf("  Energy Used: %d\n", txInfo.Receipt.EnergyUsage)
	fmt.Printf("  Net Used: %d\n", txInfo.Receipt.NetUsage)

	return nil
}

// sendToMeFromTron 执行 sendToMe 跨链交易
func sendToMeFromTron(client *tron.Client, signer *key.ECDSASigner, tokenAddr string, toAddr []byte, amount *big.Int) error {
	fromAddr := signer.TronAddress()

	fmt.Printf("From Address:   %s\n", fromAddr.String())
	fmt.Printf("Token Contract: %s\n", tokenAddr)
	fmt.Printf("To Address:     0x%x\n", toAddr)
	fmt.Printf("Amount:         %s USDT\n\n", types.ToBaseAmount(types.TokenUSDT, amount))

	// 使用桥合约 ABI
	contractABI := tron.DefaultContractABI

	// 解析代币合约地址
	tokenContractAddr, err := address.Base58ToAddress(tokenAddr)
	if err != nil {
		return fmt.Errorf("failed to parse token contract address: %w", err)
	}

	// 准备目标地址（32字节，右对齐）
	var destination [32]byte
	copy(destination[12:], toAddr) // 地址通常是20字节，放在32字节的后20字节

	// 编码 sendToMe 函数调用
	data, err := contractABI.Pack("sendToMe",
		common.BytesToAddress(tokenContractAddr.Bytes()),
		destination,
		amount)
	if err != nil {
		return fmt.Errorf("failed to encode sendToMe call: %w", err)
	}

	// 构建交易
	txExt, err := client.BuildTx(fromAddr, data)
	if err != nil {
		return fmt.Errorf("failed to build sendToMe transaction: %w", err)
	}

	// 设置更高的手续费限制用于复杂的跨链交易
	if txExt.Transaction != nil && txExt.Transaction.RawData != nil {
		txExt.Transaction.RawData.FeeLimit = 100000000 // 100 TRX fee limit for sendToMe
	}

	fmt.Printf("Transaction Parameters:\n")
	fmt.Printf("  Fee Limit:    %d TRX\n", txExt.Transaction.RawData.FeeLimit/1000000)
	fmt.Printf("  Expiration:   %d\n", txExt.Transaction.RawData.Expiration)

	// 签名并发送交易
	txHash, err := client.SendTx(txExt, signer)
	if err != nil {
		return fmt.Errorf("failed to send sendToMe transaction: %w", err)
	}

	fmt.Printf("\n✓ SendToMe transaction sent!\n")
	fmt.Printf("  Hash: %s\n", txHash)

	// 等待交易确认
	fmt.Printf("⏳ Waiting for transaction confirmation...\n")
	txInfo, err := client.WaitTransactionInfo(txHash, 3*time.Minute)
	if err != nil {
		return fmt.Errorf("failed to get transaction info: %w", err)
	}

	// 检查交易结果
	if txInfo.Receipt == nil {
		return fmt.Errorf("transaction receipt is nil")
	}

	if txInfo.Receipt.Result != core.Transaction_Result_SUCCESS {
		return fmt.Errorf("sendToMe transaction failed with result: %d", txInfo.Receipt.Result)
	}
	fmt.Printf("\n✓ SendToMe transaction confirmed!\n")
	fmt.Printf("  Block: %d\n", txInfo.BlockNumber)
	fmt.Printf("  Energy Used: %d\n", txInfo.Receipt.EnergyUsage)
	fmt.Printf("  Net Used: %d\n", txInfo.Receipt.NetUsage)

	// 打印事件日志（如果有）
	if len(txInfo.Log) > 0 {
		fmt.Printf("\nEmitted Events:\n")
		for i, log := range txInfo.Log {
			fmt.Printf("  Event %d:\n", i+1)
			fmt.Printf("    Address: %s\n", address.Address(log.Address).String())
			fmt.Printf("    Topics:  %d\n", len(log.Topics))
			if len(log.Topics) > 0 {
				fmt.Printf("    Topic 0: %s\n", hex.EncodeToString(log.Topics[0]))
			}
		}
	}

	return nil
}
