package model

import (
	"time"

	"gorm.io/gorm"
)

type TxType struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:32;not null;uniqueIndex"` // 类型名称，如跨链、聚合等
	Desc string `gorm:"size:128"`                     // 类型描述

	CreatedAt time.Time      // 创建时间
	UpdatedAt time.Time      // 更新时间
	DeletedAt gorm.DeletedAt `gorm:"index"` // 软删除
}

// CreateTxType 新增交易类型
func CreateTxType(db *gorm.DB, txType *TxType) error {
	return db.Create(txType).Error
}

// GetTxTypeByID 根据ID查询交易类型
func GetTxTypeByID(db *gorm.DB, id uint) (*TxType, error) {
	var txType TxType
	if err := db.First(&txType, id).Error; err != nil {
		return nil, err
	}
	return &txType, nil
}

// GetTxTypeByName 根据 Name 查询交易类型
func GetTxTypeByName(db *gorm.DB, name string) (*TxType, error) {
	var txType TxType
	if err := db.Where("name = ?", name).First(&txType).Error; err != nil {
		return nil, err
	}
	return &txType, nil
}

// UpdateTxType 更新交易类型
func UpdateTxType(db *gorm.DB, txType *TxType) error {
	return db.Save(txType).Error
}

// DeleteTxType 删除交易类型
func DeleteTxType(db *gorm.DB, id uint) error {
	return db.Delete(&TxType{}, id).Error
}
