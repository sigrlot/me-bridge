package model

import (
	"time"

	"gorm.io/gorm"
)

type Token struct {
	ID       uint   `gorm:"primaryKey"`
	Network  string `gorm:"size:32;not null;index:idx_network_symbol,unique"` // 所属链
	Name     string `gorm:"size:64;not null"`                                 // 币种名称
	Symbol   string `gorm:"size:32;not null;index:idx_network_symbol,unique"` // 币种符号
	Decimals uint8  `gorm:"not null"`                                         // 精度
	Address  string `gorm:"size:66"`                                          // 合约地址
	Status   uint8  `gorm:"not null;default:0"`                               // 状态，1-启用，0-禁用

	CreatedAt time.Time      // 创建时间
	UpdatedAt time.Time      // 更新时间
	DeletedAt gorm.DeletedAt `gorm:"index"` // 软删除
}

// CreateToken 新增 Token
func CreateToken(db *gorm.DB, token *Token) error {
	return db.Create(token).Error
}

// GetTokenByID 根据ID查询 Token
func GetTokenByID(db *gorm.DB, id uint) (*Token, error) {
	var token Token
	if err := db.First(&token, id).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

// GetTokenByNetworkAndSymbol 根据 Network 和 Symbol 查询 Token
func GetTokenByNetworkAndSymbol(db *gorm.DB, network, symbol string) (*Token, error) {
	var token Token
	if err := db.Where("network = ? AND symbol = ?", network, symbol).First(&token).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

// UpdateToken 更新 Token
func UpdateToken(db *gorm.DB, token *Token) error {
	return db.Save(token).Error
}

// DeleteToken 删除 Token
func DeleteToken(db *gorm.DB, id uint) error {
	return db.Delete(&Token{}, id).Error
}
