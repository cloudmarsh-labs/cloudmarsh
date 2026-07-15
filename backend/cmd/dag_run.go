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

var dagRunCmd = &cobra.Command{
	Use:   "dag-run",
	Short: "Run a DAG workflow once from Kubernetes CronJob",
	RunE: func(cmd *cobra.Command, args []string) error {
		dagID, _ := cmd.Flags().GetString("dag-id")
		tenantID, _ := cmd.Flags().GetString("tenant-id")
		dagID = strings.TrimSpace(dagID)
		tenantID = strings.TrimSpace(tenantID)
		if dagID == "" {
			return fmt.Errorf("dag-id is required")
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

		auth := service.AuthContext{
			User: service.AuthUser{
				ID:          "system:dag-cronjob",
				Username:    "dag-cronjob",
				DisplayName: "DAG CronJob",
			},
			GlobalRole:        domain.GlobalRoleSuperAdmin,
			CurrentTenantID:   tenantID,
			CurrentTenantRole: domain.TenantRoleAdmin,
		}

		run, err := dags.RunOnceSync(auth, dagID, "schedule")
		if err != nil {
			return err
		}
		log.Printf("dag %s submitted run %s status %s", dagID, run.ID, run.Status)
		return nil
	},
}

func init() {
	dagRunCmd.Flags().String("dag-id", "", "DAG workflow ID")
	dagRunCmd.Flags().String("tenant-id", domain.PlatformTenantID, "tenant ID that owns the DAG")
	rootCmd.AddCommand(dagRunCmd)
}
