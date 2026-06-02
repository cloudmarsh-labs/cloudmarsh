package cmd

import (
	"context"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"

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
		releaser := service.NewKubernetesReleaseService(cfg)
		ai := service.NewAISQLService(cfg)
		sources := service.NewSourceService(repo, cfg)
		jobs := service.NewJobService(repo, templates, releaser, ai)
		dags := service.NewDAGService(repo, jobs)
		aiTaskConsole := service.NewAITaskConsoleService(repo, jobs, sources, ai)
		jobs.StartRunTracker(context.Background())
		router := api.NewRouter(auth, admin, sources, jobs, dags, aiTaskConsole, repo)

		address := fmt.Sprintf(":%d", cfg.Port)
		log.Printf("lakehouse-platform backend listening on %s", address)
		return router.Run(address)
	},
}

func init() {
	gin.SetMode(gin.ReleaseMode)
	rootCmd.AddCommand(serveCmd)
}
