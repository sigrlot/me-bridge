package model

import (
	"time"

	"gorm.io/gorm"
)

type Tx struct {
	ID        uint    `gorm:"primaryKey"`
	TxHash    string  `gorm:"uniqueIndex;size:66;not null"` // 交易哈希
	Type      string  `gorm:"not null"`                     // 交易类型，关联交易类型表
	Nonce     uint64  `gorm:"not null"`                     // 交易 nonce
	FromChain string  `gorm:"size:32;not null"`             // 源链
	ToChain   string  `gorm:"size:32;not null"`             // 目标链
	Token     string  `gorm:"size:64;not null"`             // 币种
	Amount    float64 `gorm:"not null"`                     // 金额
	Status    string  `gorm:"size:16;not null"`             // 状态

	CreatedAt time.Time      // 创建时间
	UpdatedAt time.Time      // 更新时间
	DeletedAt gorm.DeletedAt `gorm:"index"` // 软删除
}
