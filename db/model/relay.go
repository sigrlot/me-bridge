package model

import (
	"gorm.io/gorm"
)

// Relay 表示中继器表
type Relay struct {
	ID          uint   `gorm:"primaryKey"`
	Name        string `gorm:"size:255;not null;unique"` // 中继器名称
	FromChain   string `gorm:"size:255;not null"`        // 来源链
	ToChain     string `gorm:"size:255;not null"`        // 目标链
	FromAddress string `gorm:"size:255;not null"`        // 来源链中继地址
	ToAddress   string `gorm:"size:255;not null"`        // 目标链中继地址

	CreatedAt int64          `gorm:"autoCreateTime:milli"`
	UpdatedAt int64          `gorm:"autoUpdateTime:milli"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}
