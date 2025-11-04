package v1

import (
	"github.com/st-chain/me-bridge/db/model"
	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	return Seed(db)
}

func Seed(db *gorm.DB) error {
	// 初始化区块链数据
	networks := []model.Network{
		{Name: "BSC", ChainID: 1, Desc: "Binance Smart Chain", Explorer: "https://bscscan.com"},
		{Name: "Tron", ChainID: 2, Desc: "Tron Network", Explorer: "https://tronscan.org"},
		{Name: "ME", ChainID: 3, Desc: "Meta Earth", Explorer: "https://etherscan.io"},
	}
	for _, c := range networks {
		db.FirstOrCreate(&c, model.Network{Name: c.Name})
	}

	// 初始化Token数据
	tokens := []model.Token{
		{Name: "USDT", Symbol: "USDT", Network: "BSC", Address: "", Decimals: 8},
		{Name: "USDC", Symbol: "USDC", Network: "BSC", Address: "", Decimals: 8},
		{Name: "USDT", Symbol: "USDT", Network: "Tron", Address: "", Decimals: 8},
		{Name: "USDC", Symbol: "USDC", Network: "Tron", Address: "", Decimals: 8},
	}
	for _, t := range tokens {
		db.FirstOrCreate(&t, model.Token{Symbol: t.Symbol, Network: t.Network})
	}

	// 初始化交易类型数据
	txTypes := []model.TxType{
		{Name: "SendToMeMsg", Desc: "跨入交易"},
		{Name: "OutgoingBatchMsg", Desc: "创建聚合跨出交易"},
		{Name: "OutgoingBatchConfirmMsg", Desc: "确认聚合跨出交易"},
		{Name: "RelaySetUpdateMsg", Desc: "中继器集合更新交易"},
		{Name: "RelaySetConfirmMsg", Desc: "中继器集合确认交易"},
		{Name: "AddBridgeTokenMsg", Desc: "添加桥接代币交易"},
	}
	for _, tt := range txTypes {
		db.FirstOrCreate(&tt, model.TxType{Name: tt.Name})
	}

	return nil
}
