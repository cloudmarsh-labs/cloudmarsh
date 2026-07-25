package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
	"lakehouse-platform/backend/internal/store"
)

type Handler struct {
	auth            *service.AuthService
	admin           *service.AdminService
	sources         *service.SourceService
	lakehouseAssets *service.LakehouseAssetService
	jobAcceleration *service.JobAccelerationService
	jobs            *service.JobService
	dags            *service.DAGService
	lineage         *service.LineageService
	backfillSensors *service.BackfillSensorService
	manualBackfills *service.ManualBackfillService
	aiTaskConsole   *service.AITaskConsoleService
	audit           *service.AuditService
	repo            *store.Repository
}

func NewRouter(
	auth *service.AuthService,
	admin *service.AdminService,
	sources *service.SourceService,
	lakehouseAssets *service.LakehouseAssetService,
	jobAcceleration *service.JobAccelerationService,
	jobs *service.JobService,
	dags *service.DAGService,
	lineage *service.LineageService,
	backfillSensors *service.BackfillSensorService,
	manualBackfills *service.ManualBackfillService,
	aiTaskConsole *service.AITaskConsoleService,
	audit *service.AuditService,
	repo *store.Repository,
) *gin.Engine {
	handler := &Handler{
		auth:            auth,
		admin:           admin,
		sources:         sources,
		lakehouseAssets: lakehouseAssets,
		jobAcceleration: jobAcceleration,
		jobs:            jobs,
		dags:            dags,
		lineage:         lineage,
		backfillSensors: backfillSensors,
		manualBackfills: manualBackfills,
		aiTaskConsole:   aiTaskConsole,
		audit:           audit,
		repo:            repo,
	}

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), cors())

	v1 := router.Group("/api/v1")
	{
		v1.GET("/health", handler.health)
		v1.POST("/auth/login", handler.login)

		secured := v1.Group("/")
		secured.Use(authMiddleware(auth))
		secured.Use(auditMiddleware(audit))
		secured.GET("/auth/me", handler.me)
		secured.GET("/dashboard", handler.dashboard)
		secured.GET("/lineage/map", handler.lineageMap)
		secured.GET("/backfill-sensors", handler.listBackfillSensors)
		secured.POST("/backfill-sensors", handler.createBackfillSensor)
		secured.GET("/backfill-sensors/tables", handler.listBackfillSensorTables)
		secured.GET("/backfill-sensors/tables/:id", handler.getBackfillSensorTable)
		secured.GET("/backfill-sensors/trigger-targets", handler.listBackfillSensorTriggerTargets)
		secured.GET("/backfill-sensors/:id", handler.getBackfillSensor)
		secured.PUT("/backfill-sensors/:id", handler.updateBackfillSensor)
		secured.PUT("/backfill-sensors/:id/status", handler.setBackfillSensorStatus)
		secured.POST("/backfill-sensors/:id/run", handler.runBackfillSensor)
		secured.GET("/backfill-sensors/:id/events", handler.listBackfillSensorEvents)
		secured.GET("/manual-backfills/targets", handler.listManualBackfillTargets)
		secured.GET("/manual-backfills/targets/:type/:id", handler.getManualBackfillTarget)
		secured.GET("/manual-backfills", handler.listManualBackfills)
		secured.POST("/manual-backfills", handler.submitManualBackfill)
		secured.GET("/manual-backfills/:id", handler.getManualBackfill)
		secured.POST("/manual-backfills/:id/cancel", handler.cancelManualBackfill)
		secured.DELETE("/manual-backfills/:id", handler.deleteManualBackfill)
		secured.GET("/admin/audits", handler.listOperationAudits)
		secured.GET("/admin/audits/:id", handler.getOperationAudit)
		secured.GET("/admin/tenants", handler.listTenants)
		secured.POST("/admin/tenants", handler.createTenant)
		secured.PUT("/admin/tenants/:id", handler.updateTenant)
		secured.DELETE("/admin/tenants/:id", handler.deleteTenant)
		secured.GET("/admin/users", handler.listUsers)
		secured.POST("/admin/users", handler.createUser)
		secured.PUT("/admin/users/:id", handler.updateUser)
		secured.DELETE("/admin/users/:id", handler.deleteUser)

		secured.GET("/sources", handler.listSources)
		secured.POST("/sources", handler.createSource)
		secured.POST("/sources/excel", handler.uploadExcelSource)
		secured.GET("/sources/:id", handler.getSource)
		secured.PUT("/sources/:id", handler.updateSource)
		secured.DELETE("/sources/:id", handler.deleteSource)
		secured.POST("/sources/:id/test", handler.testSource)
		secured.POST("/sources/:id/discover", handler.discoverSource)
		secured.GET("/sources/:id/tables", handler.listSourceTables)
		secured.GET("/lakehouse/assets", handler.listLakehouseAssets)
		secured.GET("/lakehouse/assets/overview", handler.getLakehouseAssetOverview)
		secured.GET("/lakehouse/assets/:id", handler.getLakehouseAsset)
		secured.PUT("/lakehouse/assets/:id/acceleration", handler.updateLakehouseAssetAcceleration)

		secured.GET("/jobs", handler.listJobs)
		secured.GET("/jobs/page", handler.listJobsPage)
		secured.GET("/jobs/catalog/sources", handler.listUsableSources)
		secured.GET("/jobs/catalog/lakehouse/tables", handler.listLakehouseCatalogTables)
		secured.GET("/jobs/catalog/sources/:id/tables", handler.listUsableSourceTables)
		secured.GET("/jobs/catalog/sources/:id/tables/:tableId", handler.getUsableSourceTable)
		secured.GET("/jobs/monitors", handler.listJobMonitors)
		secured.POST("/jobs", handler.createJob)
		secured.GET("/jobs/:id", handler.getJob)
		secured.GET("/jobs/:id/acceleration", handler.getJobAcceleration)
		secured.POST("/jobs/:id/acceleration/preview", handler.previewJobAcceleration)
		secured.PUT("/jobs/:id/acceleration/artifacts", handler.updateJobAccelerationArtifacts)
		secured.POST("/jobs/:id/acceleration/apply", handler.applyJobAcceleration)
		secured.POST("/jobs/:id/clone", handler.cloneJob)
		secured.GET("/jobs/:id/monitor", handler.getJobMonitor)
		secured.GET("/jobs/:id/runs", handler.getJobRuns)
		secured.GET("/jobs/:id/runtime-logs", handler.jobRuntimeLogs)
		secured.POST("/jobs/:id/ai-diagnosis", handler.diagnoseJob)
		secured.POST("/jobs/:id/ai-diagnosis/stream", handler.streamDiagnoseJob)
		secured.POST("/jobs/:id/runtime-logs/ai-analysis", handler.analyzeJobRuntimeLogs)
		secured.POST("/jobs/:id/runtime-logs/ai-analysis/stream", handler.streamJobRuntimeLogAnalysis)
		secured.GET("/jobs/:id/dashboard", handler.proxyJobDashboard)
		secured.GET("/jobs/:id/dashboard/*proxyPath", handler.proxyJobDashboard)
		secured.DELETE("/jobs/:id", handler.deleteJob)
		secured.PUT("/jobs/:id", handler.updateJob)
		secured.PUT("/jobs/:id/acceleration", handler.updateJobAcceleration)
		secured.PUT("/jobs/:id/artifacts", handler.updateJobArtifacts)
		secured.DELETE("/jobs/:id/artifacts", handler.resetJobArtifacts)
		secured.POST("/jobs/:id/ai-sql", handler.generateJobAISQL)
		secured.PUT("/jobs/:id/ai-sql", handler.applyJobAISQL)
		secured.POST("/jobs/:id/preview", handler.previewJob)
		secured.POST("/jobs/:id/release", handler.releaseJob)
		secured.POST("/jobs/:id/schedule/sync", handler.syncJobSchedule)
		secured.DELETE("/jobs/:id/runtime", handler.deleteJobRuntime)
		secured.GET("/jobs/:id/releases", handler.listJobReleases)
		secured.POST("/jobs/:id/releases/:releaseId/rollback", handler.rollbackJobRelease)
		secured.DELETE("/jobs/:id/releases/:releaseId", handler.deleteJobRelease)

		secured.GET("/dags", handler.listDAGs)
		secured.GET("/dags/page", handler.listDAGsPage)
		secured.POST("/dags", handler.createDAG)
		secured.GET("/dags/:id/runtime", handler.getDAGRuntime)
		secured.GET("/dags/:id", handler.getDAG)
		secured.PUT("/dags/:id", handler.updateDAG)
		secured.DELETE("/dags/:id", handler.deleteDAG)
		secured.PUT("/dags/:id/graph", handler.saveDAGGraph)
		secured.POST("/dags/:id/run", handler.runDAGOnce)

		secured.GET("/ai/conversations", handler.listAIConversations)
		secured.DELETE("/ai/conversations/:id", handler.deleteAIConversation)
		secured.GET("/ai/conversations/:id/messages", handler.listAIMessages)
		secured.GET("/ai/conversations/:id/tool-calls", handler.listAIToolCalls)
		secured.POST("/ai/task-console/messages", handler.sendAITaskConsoleMessage)
		secured.POST("/ai/task-console/messages/stream", handler.streamAITaskConsoleMessage)
		secured.POST("/ai/tool-calls/confirm", handler.confirmAIToolCall)
	}

	return router
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Tenant-ID, Idempotency-Key")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
