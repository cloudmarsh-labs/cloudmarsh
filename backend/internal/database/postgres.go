package database

import (
	"database/sql"
	"fmt"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func Connect(cfg config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DatabaseDSN), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("open sql db: %w", err)
	}
	if err := ping(sqlDB); err != nil {
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return db, nil
}

func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&domain.AppUser{},
		&domain.SourceInstance{},
		&domain.SourceTable{},
		&domain.SyncJob{},
		&domain.JobRelease{},
	); err != nil {
		return err
	}

	return migrateLegacySourceCredentials(db)
}

func ping(db *sql.DB) error {
	return db.Ping()
}

func migrateLegacySourceCredentials(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE source_instances DROP COLUMN IF EXISTS secret_ref;`,
	}

	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("run legacy migration %q: %w", statement, err)
		}
	}

	return nil
}
