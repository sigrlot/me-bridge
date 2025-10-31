package model

import (
	"gorm.io/gorm"
)

// Chain 表示区块链表
type Chain struct {
	ID       uint   `gorm:"primaryKey"`               // 主键ID
	Name     string `gorm:"size:255;not null;unique"` // 区块链名称
	ChainID  uint   `gorm:"not null;unique"`          // 区块链ID
	Desc     string `gorm:"size:512"`                 // 区块链描述
	Explorer string `gorm:"size:512"`                 // 区块链浏览器地址

	CreatedAt int64          `gorm:"autoCreateTime:milli"`
	UpdatedAt int64          `gorm:"autoUpdateTime:milli"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}
