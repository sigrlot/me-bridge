package model

import (
	"time"

	"gorm.io/gorm"
)

type Tx struct {
	ID        uint    `gorm:"primaryKey"`
	Network   string  `gorm:"size:32;not null;index:idx_network_txhash,unique"` // 网络标识
	TxHash    string  `gorm:"size:66;not null;index:idx_network_txhash,unique"` // 交易哈希
	Type      string  `gorm:"not null"`                                         // 交易类型，关联交易类型表
	Nonce     uint64  `gorm:"not null"`                                         // 交易 nonce
	FromChain string  `gorm:"size:32;not null"`                                 // 源链
	ToChain   string  `gorm:"size:32;not null"`                                 // 目标链
	Token     string  `gorm:"size:64;not null"`                                 // 币种
	Amount    float64 `gorm:"not null"`                                         // 金额
	Status    string  `gorm:"size:16;not null"`                                 // 交易状态，0-未完成，1-成功，2-失败

	CreatedAt time.Time      // 创建时间
	UpdatedAt time.Time      // 更新时间
	DeletedAt gorm.DeletedAt `gorm:"index"` // 软删除
}

// CreateTx 新增交易
func CreateTx(db *gorm.DB, tx *Tx) error {
	return db.Create(tx).Error
}

// GetTxByID 根据ID查询交易
func GetTxByID(db *gorm.DB, id uint) (*Tx, error) {
	var tx Tx
	if err := db.First(&tx, id).Error; err != nil {
		return nil, err
	}
	return &tx, nil
}

// GetTxByNetworkAndHash 根据 network 和 TxHash 查询交易
func GetTxByNetworkAndHash(db *gorm.DB, network, txHash string) (*Tx, error) {
	var tx Tx
	if err := db.Where("network = ? AND tx_hash = ?", network, txHash).First(&tx).Error; err != nil {
		return nil, err
	}
	return &tx, nil
}

// UpdateTx 更新交易
func UpdateTx(db *gorm.DB, tx *Tx) error {
	return db.Save(tx).Error
}

// DeleteTx 删除交易
func DeleteTx(db *gorm.DB, id uint) error {
	return db.Delete(&Tx{}, id).Error
}
