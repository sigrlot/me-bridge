package migrate

import (
	v1 "github.com/st-chain/me-bridge/db/migrate/v1"
	"gorm.io/gorm"
)

// Migrate 执行所有迁移步骤
func Migrate(db *gorm.DB) error {
	// v1迁移
	if err := v1.Migrate(db); err != nil {
		return err
	}

	return nil
}
