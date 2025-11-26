package grpc

import (
	"encoding/hex"
	"strings"

	cosmostx "github.com/cosmos/cosmos-sdk/types/tx"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	gogoproto "github.com/gogo/protobuf/proto"
	"github.com/st-chain/me-bridge/utils/address"
)

// TxRestriction 交易限制配置
type TxRestriction struct {
	ETHTxRestrictionFunc    ETHTxRestrictionFunc
	TronTxRestrictionFunc   TronTxRestrictionFunc
	CosmosTxRestrictionFunc CosmosTxRestrictionFunc
	CosethTxRestrictionFunc CosethTxRestrictionFunc
}

type (
	ETHTxRestrictionFunc    func(*ethtypes.Transaction) bool // ETH交易限制函数
	TronTxRestrictionFunc   func(*core.Transaction) bool     // Tron交易限制函数
	CosmosTxRestrictionFunc func(*cosmostx.SignDoc) bool     // Cosmos交易限制函数
	CosethTxRestrictionFunc func(*cosmostx.SignDoc) bool     // Coseth交易限制函数
)

var (
	// 允许的合约交易类型
	allowedContractMethods = map[string]bool{
		"ae7756d3": true, // submitBatch
		"72d8a530": true, // updateRelayerSet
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
func CreateETHBridgeRestriction(contractAddress string, allowedMethods map[string]bool) ETHTxRestrictionFunc {
	return func(tx *ethtypes.Transaction) bool {
		// 检查合约地址
		if contractAddress != "" {
			toAddr := tx.To()
			if tx.To() == nil || toAddr.String() != contractAddress {
				return false
			}
		}

		if allowedMethods != nil {
			// 检查方法签名
			if len(tx.Data()) < 4 {
				return false
			}
			methodSig := hex.EncodeToString(tx.Data()[:4])
			return allowedMethods[strings.ToLower(methodSig)]
		}

		return true
	}
}

// CreateTronBridgeRestriction 创建Tron中继器交易限制函数
func CreateTronBridgeRestriction(contractAddress string, allowedMethods map[string]bool) TronTxRestrictionFunc {
	return func(rawTx *core.Transaction) bool {
		rawData := rawTx.GetRawData()
		if rawData == nil {
			return false
		}
		contract := rawData.GetContract()
		if len(contract) == 0 {
			return false
		}
		parameter := contract[0].GetParameter()
		if parameter == nil {
			return false
		}

		// 检查合约地址
		if contractAddress != "" {
			toAddr := parameter.GetValue()
			if toAddr == nil || len(toAddr) != 21 || address.BytesToTronBase58(toAddr) != contractAddress {
				return false
			}
		}

		// 检查方法签名
		if allowedMethods != nil {
			data := parameter.GetValue()
			if len(data) < 4 {
				return false
			}
			methodSig := hex.EncodeToString(data[:4])
			return allowedMethods[strings.ToLower(methodSig)]
		}

		return true
	}
}

// CreateCosmosBridgeRestriction 创建Cosmos中继器交易限制函数
func CreateCosmosBridgeRestriction(allowedMethods map[string]bool) CosmosTxRestrictionFunc {
	return func(signDoc *cosmostx.SignDoc) bool {
		if allowedMethods != nil {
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
				if !allowedMethods[msgType] {
					return false
				}
			}
		}

		return true
	}
}

// CreateCosethBridgeRestriction 创建Coseth中继器交易限制函数
func CreateCosethBridgeRestriction(allowedMethods map[string]bool) CosethTxRestrictionFunc {
	return func(signDoc *cosmostx.SignDoc) bool {
		if allowedMethods != nil {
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
				if !allowedMethods[msgType] {
					return false
				}
			}
		}

		return true
	}
}
