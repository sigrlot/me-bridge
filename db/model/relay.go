package model

import (
	"fmt"

	"gorm.io/gorm"
)

// Relay 表示中继器表
type Relay struct {
	ID          uint   `gorm:"primaryKey"`
	Name        string `gorm:"size:255;not null;uniqueIndex"` // 中继器名称
	FromChain   string `gorm:"size:255;not null"`             // 来源链
	ToChain     string `gorm:"size:255;not null"`             // 目标链
	FromAddress string `gorm:"size:255;not null"`             // 来源链中继地址
	ToAddress   string `gorm:"size:255;not null"`             // 目标链中继地址

	CreatedAt int64          `gorm:"autoCreateTime:milli"`
	UpdatedAt int64          `gorm:"autoUpdateTime:milli"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

// CreateRelay 新增中继器
func CreateRelay(db *gorm.DB, relay *Relay) error {
	return db.Create(relay).Error
}

// GetRelayByID 根据ID查询中继器
func GetRelayByID(db *gorm.DB, id uint) (*Relay, error) {
	var relay Relay
	if err := db.First(&relay, id).Error; err != nil {
		return nil, fmt.Errorf("failed to get relay by ID %d: %w", id, err)
	}
	return &relay, nil
}

// GetRelayByName 根据 Name 查询中继器
func GetRelayByName(db *gorm.DB, name string) (*Relay, error) {
	var relay Relay
	if err := db.Where("name = ?", name).First(&relay).Error; err != nil {
		return nil, fmt.Errorf("failed to get relay by name %s: %w", name, err)
	}
	return &relay, nil
}

// UpdateRelay 更新中继器
func UpdateRelay(db *gorm.DB, relay *Relay) error {
	return db.Save(relay).Error
}

// DeleteRelay 删除中继器
func DeleteRelay(db *gorm.DB, id uint) error {
	return db.Delete(&Relay{}, id).Error
}
