package builder

import (
	"fmt"

	"github.com/st-chain/me-bridge/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// NewDBFromConfig 根据 PostgresConfig 创建数据库连接
func NewDBFromConfig(cfg config.PostgresConfig) (*gorm.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable connect_timeout=%d",
		cfg.Host,
		cfg.Port,
		cfg.User,
		cfg.Password,
		cfg.Database,
		cfg.Timeout,
	)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	// 设置连接池参数
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(int(cfg.MaxOpenConns))
	sqlDB.SetMaxIdleConns(int(cfg.MaxIdleConns))

	return db, nil
}
