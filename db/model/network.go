package model

import (
	"gorm.io/gorm"
)

// Network 表示区块链网络表
type Network struct {
	ID       uint   `gorm:"primaryKey"`                    // 主键ID
	Name     string `gorm:"size:255;not null;uniqueIndex"` // 区块链网络名称
	ChainID  uint   `gorm:"not null;uniqueIndex"`          // 区块链ID
	Desc     string `gorm:"size:512"`                      // 区块链描述
	Explorer string `gorm:"size:512"`                      // 区块链浏览器地址

	CreatedAt int64          `gorm:"autoCreateTime:milli"`
	UpdatedAt int64          `gorm:"autoUpdateTime:milli"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

// CreateNetwork 新增网络
func CreateNetwork(db *gorm.DB, network *Network) error {
	return db.Create(network).Error
}

// GetNetworkByID 根据ID查询网络
func GetNetworkByID(db *gorm.DB, id uint) (*Network, error) {
	var network Network
	if err := db.First(&network, id).Error; err != nil {
		return nil, err
	}
	return &network, nil
}

// UpdateNetwork 更新网络
func UpdateNetwork(db *gorm.DB, network *Network) error {
	return db.Save(network).Error
}

// DeleteNetwork 删除网络
func DeleteNetwork(db *gorm.DB, id uint) error {
	return db.Delete(&Network{}, id).Error
}
