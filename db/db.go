package db

import (
	"fmt"
	"sync"

	"github.com/st-chain/me-bridge/db/migrate"
	"github.com/st-chain/me-bridge/db/model"

	"gorm.io/gorm"
)

// rootDB 全局数据库实例
var (
	rootDB *gorm.DB
	once   sync.Once
)

func GetRootDB() (*gorm.DB, error) {
	if rootDB == nil {
		return nil, fmt.Errorf("root database is nil")
	}
	return rootDB, nil
}

func SetRootDB(db *gorm.DB) {
	once.Do(func() {
		rootDB = db
	})
}

// 初始化数据库并迁移表
func InitDB(db *gorm.DB) error {
	// 运行数据库迁移
	err := db.AutoMigrate(&model.Network{}, &model.Token{}, &model.Relay{}, &model.Tx{}, &model.TxType{}, &model.Confirm{})
	if err != nil {
		return err
	}

	// 执行自定义迁移脚本
	err = migrate.Migrate(db)
	if err != nil {
		return err
	}

	return nil
}
