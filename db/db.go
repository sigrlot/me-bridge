package db

import (
	"github.com/st-chain/me-bridge/db/migrate"
	"github.com/st-chain/me-bridge/db/model"

	"gorm.io/gorm"
)

// 全局数据库实例
var RootDB *gorm.DB

// SetRootDB 设置全局数据库实例
func SetRootDB(db *gorm.DB) {
	RootDB = db
}

// 初始化数据库并迁移表
func InitDB(db *gorm.DB) error {
	// 运行数据库迁移
	db.AutoMigrate(&model.Network{}, &model.Token{}, &model.Relay{}, &model.Tx{}, &model.TxType{}, &model.Confirm{})

	// 执行自定义迁移脚本
	err := migrate.Migrate(db)
	if err != nil {
		return err
	}

	return nil
}
