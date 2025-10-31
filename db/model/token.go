package model

import (
	"time"

	"gorm.io/gorm"
)

type Token struct {
	ID       uint   `gorm:"primaryKey"`
	Name     string `gorm:"size:64;not null;uniqueIndex"` // 币种名称
	Symbol   string `gorm:"size:32;not null;uniqueIndex"` // 币种符号
	Decimals uint8  `gorm:"not null"`                     // 精度
	Chain    string `gorm:"size:32;not null"`             // 所属链
	Address  string `gorm:"size:66"`                      // 合约地址
	Status   uint8  `gorm:"not null;default:0"`           // 状态，1-启用，0-禁用

	CreatedAt time.Time      // 创建时间
	UpdatedAt time.Time      // 更新时间
	DeletedAt gorm.DeletedAt `gorm:"index"` // 软删除
}
