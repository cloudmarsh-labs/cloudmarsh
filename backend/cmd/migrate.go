package cmd

import (
	"github.com/spf13/cobra"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/database"
)

// migrateCmd runs the same idempotent database migration used by the API
// server, but as a short-lived command suitable for a Kubernetes Job. Keeping
// this separate from serve makes migration ordering explicit in the installer
// and avoids racing multiple API replicas during an upgrade.
var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Apply the platform PostgreSQL schema migrations and exit",
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg := config.Load()
		db, err := database.Connect(cfg)
		if err != nil {
			return err
		}
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		defer sqlDB.Close()
		return database.Migrate(db)
	},
}

func init() {
	rootCmd.AddCommand(migrateCmd)
}
