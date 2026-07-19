package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"

	"lakehouse-platform/backend/internal/alert"
	"lakehouse-platform/backend/internal/api"
	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/database"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
	"lakehouse-platform/backend/internal/store"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the lakehouse-platform backend API server",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.Load()
		runCtx, cancel := context.WithCancel(cmd.Context())
		defer cancel()

		db, err := database.Connect(cfg)
		if err != nil {
			return err
		}
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		defer func() {
			if closeErr := sqlDB.Close(); closeErr != nil {
				log.Printf("close postgres connection pool failed: %v", closeErr)
			}
		}()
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
		defer releaser.CloseIdleConnections()
		ai := service.NewAISQLService(cfg)
		defer ai.CloseIdleConnections()
		alerts := alert.NewService(cfg)
		defer alerts.CloseIdleConnections()
		sources := service.NewSourceService(repo, cfg)
		lakehouseAssets := service.NewLakehouseAssetService(repo, cfg)
		jobAcceleration := service.NewJobAccelerationService(repo, lakehouseAssets, templates)
		lineage := service.NewLineageService(repo, templates)
		backfillSensors := service.NewBackfillSensorService(repo, cfg)
		jobs := service.NewJobService(repo, templates, releaser, ai, alerts)
		jobAcceleration.SetRunTrackerService(jobs.RunTracker())
		jobs.SetJobAccelerationHook(jobAcceleration)
		jobs.SetRuntimeLogArchiveService(service.NewRuntimeLogArchiveService(repo, releaser))
		jobs.SetLineageService(lineage)
		dags := service.NewDAGService(repo, jobs, alerts)
		manualBackfills, err := service.NewManualBackfillService(repo, cfg, jobs, dags)
		if err != nil {
			return err
		}
		dags.SetRunEventHandler(manualBackfills.ReconcileDAGRuntimeChanged)
		backfillSensors.SetRuntimeServices(jobs, dags)
		jobs.SetDAGRunFailer(dags)
		jobs.SetKubernetesRunEventHandler(func(ctx context.Context, job domain.SyncJob) error {
			if err := dags.ReconcileRunningDAGRunsForJob(ctx, job); err != nil {
				return err
			}
			return manualBackfills.ReconcileRuntimeChanged(ctx, job.ID)
		})
		if err := backfillSensors.ReconcileSchedules(runCtx); err != nil {
			return err
		}
		aiTaskConsole := service.NewAITaskConsoleService(repo, jobs, sources, ai)
		audit := service.NewAuditService(repo)
		manualBackfills.StartBackgroundWorker(runCtx)
		dags.StartBackgroundRecovery(runCtx)
		jobs.StartRunTracker(runCtx)
		router := api.NewRouter(auth, admin, sources, lakehouseAssets, jobAcceleration, jobs, dags, lineage, backfillSensors, manualBackfills, aiTaskConsole, audit, repo)

		address := fmt.Sprintf(":%d", cfg.Port)
		listener, err := net.Listen("tcp", address)
		if err != nil {
			return err
		}
		server := &http.Server{
			Addr:              address,
			Handler:           router,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		log.Printf("lakehouse-platform backend listening on %s", address)
		serveErr := serveHTTPUntilShutdown(runCtx, server, listener, gracefulShutdownTimeout)
		cancel()

		jobs.BeginShutdown()
		jobAcceleration.BeginShutdown()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), gracefulShutdownTimeout)
		defer shutdownCancel()
		waitErr := waitForShutdown(
			shutdownCtx,
			jobs.WaitForBackground,
			dags.WaitForBackground,
			manualBackfills.WaitForBackground,
			jobAcceleration.WaitForBackground,
		)
		return errors.Join(serveErr, waitErr)
	},
}

func init() {
	gin.SetMode(gin.ReleaseMode)
	rootCmd.AddCommand(serveCmd)
}
