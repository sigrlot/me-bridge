package main

import (
	"fmt"

	"github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	"github.com/cosmos/gogoproto/proto"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/evmos/ethermint/crypto/ethsecp256k1"
)

func main() {
	var err error

	// 示例 1: BSC 到 ME 的跨链转账
	// err = BscToMeTransactionExample()
	// if err != nil {
	// 	fmt.Printf("\n❌ BSC to ME Error: %v\n", err)
	// 	return
	// }

	// 示例 2: ME 到 BSC 的跨链转账
	// err = MeToBscTransactionExample()
	// if err != nil {
	// 	fmt.Printf("\n❌ ME to BSC Error: %v\n", err)
	// 	return
	// }

	// 示例 3: Tron 到 ME 的跨链转账
	// err = TronToMeTransactionExample()
	// if err != nil {
	// 	fmt.Printf("\n❌ Tron to ME Error: %v\n", err)
	// 	return
	// }

	// 示例 4: ME 到 Tron 的跨链转账
	err = MeToTronTransactionExample()
	if err != nil {
		fmt.Printf("\n❌ BSC to ME Error: %v\n", err)
		return
	}
}

func BuildTxEth(chainId string, sequence, accountNumber uint64, privKey *ethsecp256k1.PrivKey, gasPrice string, gasLimit uint64, msgs []sdk.Msg) (*tx.TxRaw, error) {
	txBodyMessage := make([]*types.Any, 0)
	for i := 0; i < len(msgs); i++ {
		msgAnyValue, err := types.NewAnyWithValue(msgs[i])
		if err != nil {
			return nil, err
		}
		txBodyMessage = append(txBodyMessage, msgAnyValue)
	}

	txBody := &tx.TxBody{
		Messages:                    txBodyMessage,
		Memo:                        "",
		TimeoutHeight:               0,
		ExtensionOptions:            nil,
		NonCriticalExtensionOptions: nil,
	}
	txBodyBytes, err := proto.Marshal(txBody)
	if err != nil {
		return nil, err
	}

	pubAny, err := types.NewAnyWithValue(privKey.PubKey())
	if err != nil {
		return nil, err
	}
	// requiredFees, err := CalcGasFee(gasPrice, gasLimit)
	// if err != nil {
	// 	return nil, err
	// }

	authInfo := &tx.AuthInfo{
		SignerInfos: []*tx.SignerInfo{
			{
				PublicKey: pubAny,
				ModeInfo: &tx.ModeInfo{
					Sum: &tx.ModeInfo_Single_{
						Single: &tx.ModeInfo_Single{Mode: signing.SignMode_SIGN_MODE_DIRECT},
					},
				},
				Sequence: sequence,
			},
		},
		Fee: &tx.Fee{
			Amount:   sdk.NewCoins(sdk.NewInt64Coin("umec", 50000)),
			GasLimit: gasLimit,
			Payer:    "",
			Granter:  "",
		},
	}

	txAuthInfoBytes, err := proto.Marshal(authInfo)
	if err != nil {
		return nil, err
	}
	signDoc := &tx.SignDoc{
		BodyBytes:     txBodyBytes,
		AuthInfoBytes: txAuthInfoBytes,
		ChainId:       chainId,
		AccountNumber: accountNumber,
	}
	signatures, err := proto.Marshal(signDoc)
	if err != nil {
		return nil, err
	}
	sign, err := privKey.Sign(signatures)
	if err != nil {
		return nil, err
	}
	return &tx.TxRaw{
		BodyBytes:     txBodyBytes,
		AuthInfoBytes: signDoc.AuthInfoBytes,
		Signatures:    [][]byte{sign},
	}, nil
}
