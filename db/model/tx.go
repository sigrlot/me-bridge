package model

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// Tx 表示交易表
type Tx struct {
	ID        uint   `gorm:"primaryKey"`
	Network   string `gorm:"size:32;not null;index:idx_network_txhash,unique"` // 网络标识
	Height    uint64 `gorm:"not null"`                                         // 区块高度
	Hash      string `gorm:"size:66;not null;index:idx_network_txhash,unique"` // 交易哈希
	Type      string `gorm:"not null"`                                         // 交易类型，关联交易类型表
	Direction string `gorm:"size:32;not null"`                                 // 交易方向
	NonceType string `gorm:"size:32;not null"`                                 // 交易 nonce 类型
	Nonce     uint64 `gorm:"not null"`                                         // 交易 nonce
	RelayName string `gorm:"size:255;not null"`                                // 中继名称
	RelayTx   string `gorm:"size:66"`                                          // 中继触发交易哈希(不做强制检查)
	Msg       string `gorm:"type:jsonb"`                                       // 交易消息
	// Event        string `gorm:"type:jsonb"`                                       // 事件
	// RawLogs      string `gorm:"type:jsonb"`                                       // 交易原始日志
	// Status string `gorm:"size:16;not null"` // 交易状态，0-未完成，1-成功，2-失败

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
		return nil, fmt.Errorf("failed to get transaction by ID %d: %w", id, err)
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
