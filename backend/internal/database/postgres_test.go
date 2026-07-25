package database

import (
	"os"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestMigrateSerializesConcurrentCallers(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_MIGRATION_TEST_DSN"))
	if dsn == "" {
		t.Skip("set POSTGRES_MIGRATION_TEST_DSN to run concurrent migration test")
	}

	dbs := make([]*gorm.DB, 2)
	for index := range dbs {
		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
		if err != nil {
			t.Fatalf("open postgres connection %d: %v", index, err)
		}
		dbs[index] = db
	}

	start := make(chan struct{})
	errors := make(chan error, len(dbs))
	for _, db := range dbs {
		db := db
		go func() {
			<-start
			errors <- Migrate(db)
		}()
	}
	close(start)

	for range dbs {
		if err := <-errors; err != nil {
			t.Fatalf("concurrent Migrate() error = %v", err)
		}
	}
}
