package grpc

import (
	"fmt"
	"strings"

	cosmostx "github.com/cosmos/cosmos-sdk/types/tx"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	gogoproto "github.com/gogo/protobuf/proto"
)

var (
	// 允许的合约交易类型
	allowedContractMethods = map[string]bool{
		"0xae7756d3": true, // submitBatch
		"0x72d8a530": true, // updateRelayerSet
	}

	// 允许的Meta交易类型
	allowedMetaMsgTypes = map[string]bool{
		"/metaearth.gravity.v1.MsgRelayerSetConfirm":     true,
		"/metaearth.gravity.v1.MsgRelayerSetUpdateClaim": true,
		"/metaearth.gravity.v1.MsgBridgeTokenClaim":      true,
		"/metaearth.gravity.v1.MsgSendToMeClaim":         true,
		"/metaearth.gravity.v1.MsgRequestBatch":          true,
		"/metaearth.gravity.v1.MsgConfirmBatch":          true,
		"/metaearth.gravity.v1.MsgSendToExternalClaim":   true,
	}
)

// CreateETHBridgeRestriction 创建ETH中继器交易限制函数
func CreateETHBridgeRestriction(to string) ETHTxRestrictionFunc {
	return func(tx *ethtypes.Transaction) bool {
		// 检查to地址
		toAddr := tx.To()
		if tx.To() == nil || toAddr.String() != to {
			return false
		}

		// 检查方法签名
		if len(tx.Data()) < 4 {
			return false
		}

		// 检查交易类型
		methodSig := fmt.Sprintf("0x%x", tx.Data()[:4])

		return allowedContractMethods[strings.ToLower(methodSig)]
	}
}

// CreateTronBridgeRestriction 创建Tron中继器交易限制函数
func CreateTronBridgeRestriction(to string) TronTxRestrictionFunc {
	return func(rawTx *core.Transaction) bool {
		// 检查to地址
		toAddr := rawTx.GetRawData().GetContract()[0].GetParameter().GetValue()
		if len(toAddr) != 21 {
			return false
		}
		if toAddr == nil || utils.BytesToTronBase58(toAddr) != to {

		// 检查方法签名
		data = rawTx.GetRawData().GetContract()[0].GetParameter().GetValue()
		if len(data) < 4 {
			return false
		}

		methodSig := fmt.Sprintf("0x%x", data[:4])

		return allowedContractMethods[strings.ToLower(methodSig)]
	}
}

// CreateCosmosBridgeRestriction 创建Cosmos中继器交易限制函数
func CreateCosmosBridgeRestriction() CosmosTxRestrictionFunc {
	return func(signDoc *cosmostx.SignDoc) bool {
		var txBody cosmostx.TxBody
		if err := gogoproto.Unmarshal(signDoc.BodyBytes, &txBody); err != nil {
			return false
		}

		// 检查交易中的消息类型
		for _, msgAny := range txBody.Messages {
			if msgAny == nil {
				return false
			}
			msgType := msgAny.TypeUrl
			if !allowedMetaMsgTypes[msgType] {
				return false
			}
		}
		return true
	}
}

// CreateCosethBridgeRestriction 创建Coseth中继器交易限制函数
func CreateCosethBridgeRestriction() CosmosTxRestrictionFunc {
	return func(signDoc *cosmostx.SignDoc) bool {
		var txBody cosmostx.TxBody
		if err := gogoproto.Unmarshal(signDoc.BodyBytes, &txBody); err != nil {
			return false
		}

		// 检查交易中的消息类型
		for _, msgAny := range txBody.Messages {
			if msgAny == nil {
				return false
			}
			msgType := msgAny.TypeUrl
			if !allowedMetaMsgTypes[msgType] {
				return false
			}
		}
		return true
	}
}
