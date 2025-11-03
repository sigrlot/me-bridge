package model

import (
	"time"

	"gorm.io/gorm"
)

type Confirm struct {
	ID            uint   `gorm:"primaryKey"`
	RelayAddress  string `gorm:"size:64;not null;uniqueIndex"` // 中继名称
	TxHash        string `gorm:"size:66;not null;uniqueIndex"` // 交易哈希
	ConfirmTxHash string `gorm:"size:66;not null;uniqueIndex"` // 确认交易哈希

	CreatedAt time.Time      // 创建时间
	UpdatedAt time.Time      // 更新时间
	DeletedAt gorm.DeletedAt `gorm:"index"` // 软删除
}

// CreateConfirm 新增确认
func CreateConfirm(db *gorm.DB, confirm *Confirm) error {
	return db.Create(confirm).Error
}

// GetConfirmByID 根据ID查询确认
func GetConfirmByID(db *gorm.DB, id uint) (*Confirm, error) {
	var confirm Confirm
	if err := db.First(&confirm, id).Error; err != nil {
		return nil, err
	}
	return &confirm, nil
}

// GetConfirmByRelayAddress 根据 RelayAddress 查询确认
func GetConfirmByRelayAddress(db *gorm.DB, relayAddress string) (*Confirm, error) {
	var confirm Confirm
	if err := db.Where("relay_address = ?", relayAddress).First(&confirm).Error; err != nil {
		return nil, err
	}
	return &confirm, nil
}

// GetConfirmByConfirmTxHash 根据 ConfirmTxHash 查询确认
func GetConfirmByConfirmTxHash(db *gorm.DB, confirmTxHash string) (*Confirm, error) {
	var confirm Confirm
	if err := db.Where("confirm_tx_hash = ?", confirmTxHash).First(&confirm).Error; err != nil {
		return nil, err
	}
	return &confirm, nil
}

// UpdateConfirm 更新确认
func UpdateConfirm(db *gorm.DB, confirm *Confirm) error {
	return db.Save(confirm).Error
}

// DeleteConfirm 删除确认
func DeleteConfirm(db *gorm.DB, id uint) error {
	return db.Delete(&Confirm{}, id).Error
}
