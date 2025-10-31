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
