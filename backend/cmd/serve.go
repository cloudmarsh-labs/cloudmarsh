package cmd

import (
	"context"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"

	"lakehouse-platform/backend/internal/alert"
	"lakehouse-platform/backend/internal/api"
	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/database"
	"lakehouse-platform/backend/internal/service"
	"lakehouse-platform/backend/internal/store"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the lakehouse-platform backend API server",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.Load()

		db, err := database.Connect(cfg)
		if err != nil {
			return err
		}
		if err := database.Migrate(db); err != nil {
			return err
		}
		repo := store.NewRepository(db)
		auth := service.NewAuthService(repo, cfg)
		if err := auth.EnsureBootstrapUser(); err != nil {
			return err
		}
		admin := service.NewAdminService(repo)
		templates := service.NewArtifactTemplateService(cfg)
		if err := templates.LoadRuntimeTemplates(repo); err != nil {
			return err
		}
		releaser := service.NewKubernetesReleaseService(cfg)
		ai := service.NewAISQLService(cfg)
		alerts := alert.NewService(cfg)
		sources := service.NewSourceService(repo, cfg)
		lakehouseAssets := service.NewLakehouseAssetService(repo, cfg)
		jobAcceleration := service.NewJobAccelerationService(repo, lakehouseAssets, templates)
		lineage := service.NewLineageService(repo, templates)
		backfillSensors := service.NewBackfillSensorService(repo, cfg)
		jobs := service.NewJobService(repo, templates, releaser, ai, alerts)
		jobAcceleration.SetRunTrackerService(jobs.RunTracker())
		jobs.SetJobAccelerationHook(jobAcceleration)
		jobs.SetLineageService(lineage)
		dags := service.NewDAGService(repo, jobs, alerts)
		manualBackfills, err := service.NewManualBackfillService(repo, cfg, jobs, dags)
		if err != nil {
			return err
		}
		backfillSensors.SetRuntimeServices(jobs, dags)
		jobs.SetDAGRunFailer(dags)
		if err := backfillSensors.ReconcileSchedules(context.Background()); err != nil {
			return err
		}
		aiTaskConsole := service.NewAITaskConsoleService(repo, jobs, sources, ai)
		audit := service.NewAuditService(repo)
		jobs.StartRunTracker(context.Background())
		dags.StartBackgroundRecovery(context.Background())
		manualBackfills.StartBackgroundWorker(context.Background())
		router := api.NewRouter(auth, admin, sources, lakehouseAssets, jobAcceleration, jobs, dags, lineage, backfillSensors, manualBackfills, aiTaskConsole, audit, repo)

		address := fmt.Sprintf(":%d", cfg.Port)
		log.Printf("lakehouse-platform backend listening on %s", address)
		return router.Run(address)
	},
}

func init() {
	gin.SetMode(gin.ReleaseMode)
	rootCmd.AddCommand(serveCmd)
}
