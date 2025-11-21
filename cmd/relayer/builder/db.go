package builder

import (
	// "fmt"

	"github.com/st-chain/me-bridge/config"
	// "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// NewDBFromConfig 根据 PostgresConfig 创建数据库连接
func NewDBFromConfig(conf *config.PostgresConfig) (*gorm.DB, error) {
	return nil, nil

	// if conf.Timeout == 0 {
	// 	conf.Timeout = 30
	// }
	// dsn := fmt.Sprintf(
	// 	"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable connect_timeout=%d",
	// 	conf.Host,
	// 	conf.Port,
	// 	conf.User,
	// 	conf.Password,
	// 	conf.Database,
	// 	conf.Timeout,
	// )
	// db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	// if err != nil {
	// 	return nil, fmt.Errorf("failed to connect to database: %w", err)
	// }

	// // 设置连接池参数
	// sqlDB, err := db.DB()
	// if err != nil {
	// 	return nil, fmt.Errorf("failed to get sql.DB from gorm DB: %w", err)
	// }

	// if conf.MaxOpenConns == 0 {
	// 	conf.MaxOpenConns = 100
	// }
	// sqlDB.SetMaxOpenConns(int(conf.MaxOpenConns))

	// if conf.MaxIdleConns == 0 {
	// 	conf.MaxIdleConns = 10
	// }
	// sqlDB.SetMaxIdleConns(int(conf.MaxIdleConns))

	// return db, nil
}
