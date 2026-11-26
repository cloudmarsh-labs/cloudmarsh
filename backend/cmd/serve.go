package cmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
				slog.Error("close postgres connection pool failed", "error", closeErr)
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
		lineage := service.NewLineageService(repo, templates)
		backfillSensors := service.NewBackfillSensorService(repo, cfg)
		jobs := service.NewJobService(repo, templates, releaser, ai, alerts)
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
			if err := manualBackfills.ReconcileRuntimeChanged(ctx, job.ID); err != nil {
				return err
			}
			return jobs.ReconcileAccelerationRunEvent(ctx, job)
		})
		if err := backfillSensors.ReconcileSchedules(runCtx); err != nil {
			return err
		}
		audit := service.NewAuditService(repo)
		grafanaEmbed, err := service.NewGrafanaEmbedService(cfg)
		if err != nil {
			return err
		}
		if !grafanaEmbed.Enabled() {
			slog.Warn("Grafana JWT SSO is disabled; mount GRAFANA_JWT_PRIVATE_KEY_FILE to enable it")
		}
		manualBackfills.StartBackgroundWorker(runCtx)
		dags.StartBackgroundRecovery(runCtx)
		jobs.StartRunTracker(runCtx)
		flinkSQLAgent := service.NewFlinkSQLAgentService(cfg)
		defer flinkSQLAgent.CloseIdleConnections()
		consoleArtifactCfg := config.LoadConsoleArtifactMinio()
		consoleArtifacts, err := service.NewConsoleArtifactService(service.ConsoleArtifactConfig{
			PublicEndpoint: consoleArtifactCfg.PublicEndpoint,
			Bucket:         consoleArtifactCfg.Bucket,
			AccessKey:      consoleArtifactCfg.AccessKey,
			SecretKey:      consoleArtifactCfg.SecretKey,
			Region:         consoleArtifactCfg.Region,
		})
		if err != nil {
			return err
		}
		trinoQueries := service.NewTrinoQueryService(cfg, auth)
		trinoAccess := service.NewTrinoAccessControlService(repo, cfg.TrinoCatalog, cfg.TrinoSuperAdminPrincipal, cfg.TrinoAccessControlBaseRulesFile)
		trinoQueryQueue := service.NewTrinoQueryQueue(cfg, trinoQueries)
		trinoQueryQueue.Start()
		defer trinoQueryQueue.Stop()
		amoro := service.NewAmoroService(cfg)
		if cfg.TrinoAccessControlConfigMapName != "" {
			trinoAccess.SetBaseRulesReader(func(ctx context.Context) ([]byte, error) {
				return releaser.ReadConfigMapData(
					ctx,
					cfg.TrinoAccessControlConfigMapNamespace,
					cfg.TrinoAccessControlConfigMapName,
					cfg.TrinoAccessControlConfigMapKey,
				)
			})
		}
		router := api.NewRouter(auth, admin, sources, lakehouseAssets, nil, jobs, dags, lineage, backfillSensors, manualBackfills, audit, grafanaEmbed, flinkSQLAgent, consoleArtifacts, trinoQueries, trinoAccess, trinoQueryQueue, repo, amoro)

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
		slog.Info("lakehouse-platform backend listening", "address", address)
		serveErr := serveHTTPUntilShutdown(runCtx, server, listener, gracefulShutdownTimeout)
		cancel()

		jobs.BeginShutdown()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), gracefulShutdownTimeout)
		defer shutdownCancel()
		waitErr := waitForShutdown(
			shutdownCtx,
			jobs.WaitForBackground,
			dags.WaitForBackground,
			manualBackfills.WaitForBackground,
		)
		return errors.Join(serveErr, waitErr)
	},
}

func init() {
	gin.SetMode(gin.ReleaseMode)
	rootCmd.AddCommand(serveCmd)
}
