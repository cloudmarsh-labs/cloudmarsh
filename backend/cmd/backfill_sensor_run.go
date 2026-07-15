package cmd

import (
	"fmt"
	"log"
	"strings"

	"github.com/spf13/cobra"

	"lakehouse-platform/backend/internal/alert"
	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/database"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
	"lakehouse-platform/backend/internal/store"
)

var backfillSensorRunCmd = &cobra.Command{
	Use:   "backfill-sensor-run",
	Short: "Run a backfill sensor once from Kubernetes CronJob",
	RunE: func(cmd *cobra.Command, args []string) error {
		sensorID, _ := cmd.Flags().GetString("sensor-id")
		tenantID, _ := cmd.Flags().GetString("tenant-id")
		sensorID = strings.TrimSpace(sensorID)
		tenantID = strings.TrimSpace(tenantID)
		if sensorID == "" {
			return fmt.Errorf("sensor-id is required")
		}
		if tenantID == "" {
			tenantID = domain.PlatformTenantID
		}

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
		if err := database.Migrate(db); err != nil {
			return err
		}

		repo := store.NewRepository(db)
		templates := service.NewArtifactTemplateService(cfg)
		if err := templates.LoadRuntimeTemplates(repo); err != nil {
			return err
		}
		releaser := service.NewKubernetesReleaseService(cfg)
		defer releaser.CloseIdleConnections()
		alerts := alert.NewService(cfg)
		defer alerts.CloseIdleConnections()
		ai := service.NewAISQLService(cfg)
		defer ai.CloseIdleConnections()
		lineage := service.NewLineageService(repo, templates)
		jobs := service.NewJobService(repo, templates, releaser, ai, alerts)
		jobs.SetLineageService(lineage)
		dags := service.NewDAGService(repo, jobs, alerts)
		jobs.SetDAGRunFailer(dags)
		backfillSensors := service.NewBackfillSensorService(repo, cfg)
		backfillSensors.SetRuntimeServices(jobs, dags)

		if err := backfillSensors.RunScheduledWithContext(cmd.Context(), tenantID, sensorID); err != nil {
			return err
		}
		log.Printf("backfill sensor %s scheduled scan finished", sensorID)
		return nil
	},
}

func init() {
	backfillSensorRunCmd.Flags().String("sensor-id", "", "backfill sensor ID")
	backfillSensorRunCmd.Flags().String("tenant-id", domain.PlatformTenantID, "tenant ID that owns the backfill sensor")
	rootCmd.AddCommand(backfillSensorRunCmd)
}
