package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
	"lakehouse-platform/backend/internal/store"
)

type Handler struct {
	auth             *service.AuthService
	admin            *service.AdminService
	sources          *service.SourceService
	lakehouseAssets  *service.LakehouseAssetService
	jobAcceleration  *service.JobAccelerationService
	jobs             *service.JobService
	dags             *service.DAGService
	lineage          *service.LineageService
	backfillSensors  *service.BackfillSensorService
	manualBackfills  *service.ManualBackfillService
	audit            *service.AuditService
	grafana          *service.GrafanaEmbedService
	flinkSQLAgent    *service.FlinkSQLAgentService
	consoleArtifacts *service.ConsoleArtifactService
	trinoQueries     *service.TrinoQueryService
	trinoQueryQueue  *service.TrinoQueryQueue
	trinoAccess      *service.TrinoAccessControlService
	amoro            *service.AmoroService
	repo             *store.Repository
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
	audit *service.AuditService,
	grafana *service.GrafanaEmbedService,
	flinkSQLAgent *service.FlinkSQLAgentService,
	consoleArtifacts *service.ConsoleArtifactService,
	trinoQueries *service.TrinoQueryService,
	trinoAccess *service.TrinoAccessControlService,
	trinoQueryQueue *service.TrinoQueryQueue,
	repo *store.Repository,
	amoroServices ...*service.AmoroService,
) *gin.Engine {
	var amoro *service.AmoroService
	if len(amoroServices) > 0 {
		amoro = amoroServices[0]
	}
	handler := &Handler{
		auth:             auth,
		admin:            admin,
		sources:          sources,
		lakehouseAssets:  lakehouseAssets,
		jobAcceleration:  jobAcceleration,
		jobs:             jobs,
		dags:             dags,
		lineage:          lineage,
		backfillSensors:  backfillSensors,
		manualBackfills:  manualBackfills,
		audit:            audit,
		grafana:          grafana,
		flinkSQLAgent:    flinkSQLAgent,
		consoleArtifacts: consoleArtifacts,
		trinoQueries:     trinoQueries,
		trinoAccess:      trinoAccess,
		trinoQueryQueue:  trinoQueryQueue,
		amoro:            amoro,
		repo:             repo,
	}

	router := gin.New()
	router.Use(requestIDMiddleware(), structuredRequestLogger(), structuredRecovery(), cors())

	v1 := router.Group("/api/v1")
	{
		v1.GET("/health", handler.health)
		v1.POST("/auth/login", handler.login)
		v1.POST("/auth/agent-token", handler.agentToken)
		v1.GET("/auth/trino-jwks.json", handler.trinoJWKS)
		// This endpoint is intended for the internal Trino coordinator URL
		// configured as security.config-file. Do not expose it through the
		// public frontend proxy.
		v1.GET("/auth/trino-access-control.json", handler.trinoAccessControlRules)
		v1.POST("/ai/console/artifacts", handler.registerConsoleArtifact)

		secured := v1.Group("/")
		secured.Use(authMiddleware(auth))
		secured.Use(auditMiddleware(audit))
		secured.GET("/auth/me", handler.me)
		secured.GET("/amoro/catalogs", handler.amoroCatalogs)
		secured.GET("/amoro/catalogs/:catalog/databases", handler.amoroDatabases)
		secured.GET("/amoro/catalogs/:catalog/databases/:db/tables", handler.amoroTables)
		secured.GET("/amoro/optimizer-groups", handler.amoroOptimizerGroups)
		secured.GET("/amoro/optimizer-containers", handler.amoroOptimizerContainers)
		secured.POST("/amoro/optimizer-groups", handler.amoroCreateOptimizerGroup)
		secured.PUT("/amoro/optimizer-groups/:id", handler.amoroUpdateOptimizerGroup)
		secured.DELETE("/amoro/optimizer-groups/:id", handler.amoroDeleteOptimizerGroup)
		secured.GET("/amoro/optimizers", handler.amoroOptimizers)
		secured.POST("/amoro/optimizers", handler.amoroCreateOptimizer)
		secured.DELETE("/amoro/optimizers/:resourceId", handler.amoroReleaseOptimizer)
		secured.GET("/amoro/optimizing-processes", handler.amoroOptimizingProcesses)
		secured.GET("/amoro/optimizing-tasks", handler.amoroOptimizingTasks)
		secured.GET("/amoro/overview", handler.amoroOverview)
		secured.GET("/features", handler.features)
		secured.POST("/auth/trino-token", handler.trinoToken)
		secured.GET("/trino/catalogs", handler.trinoCatalogs)
		secured.POST("/trino/query", handler.trinoQuery)
		secured.GET("/trino/query-queue", handler.listTrinoQueryQueue)
		secured.POST("/trino/query-queue", handler.submitTrinoQueryQueue)
		secured.GET("/trino/query-queue/:id", handler.getTrinoQueryQueueEntry)
		secured.GET("/trino/query-queue/:id/result", handler.getTrinoQueryQueueResult)
		secured.POST("/trino/query-queue/:id/cancel", handler.cancelTrinoQueryQueueEntry)
		secured.GET("/dashboard", handler.dashboard)
		secured.GET("/dashboard/run-trend", handler.dashboardRunTrend)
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
		secured.GET("/admin/permission-groups", handler.listPermissionGroups)
		secured.POST("/admin/permission-groups", handler.createPermissionGroup)
		secured.PUT("/admin/permission-groups/:id", handler.updatePermissionGroup)
		secured.DELETE("/admin/permission-groups/:id", handler.deletePermissionGroup)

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

		secured.GET("/jobs", handler.listJobs)
		secured.GET("/jobs/page", handler.listJobsPage)
		secured.GET("/jobs/catalog/sources", handler.listUsableSources)
		secured.GET("/catalog/amoro", handler.getLakehouseCatalog)
		secured.GET("/jobs/catalog/lakehouse/tables", handler.listLakehouseCatalogTables)
		secured.GET("/jobs/catalog/lakehouse/table-structure", handler.getLakehouseTableStructure)
		secured.GET("/jobs/catalog/sources/:id/tables", handler.listUsableSourceTables)
		secured.GET("/jobs/catalog/sources/:id/tables/:tableId", handler.getUsableSourceTable)
		secured.GET("/jobs/catalog/sources/:id/tables/:tableId/kafka-schema", handler.getKafkaTableSchema)
		secured.POST("/jobs/sql-draft", handler.createJobSQLDraft)
		secured.GET("/jobs/postgres-cdc-capability", handler.postgreSQLCDCCapability)
		secured.GET("/jobs/monitors", handler.listJobMonitors)
		secured.POST("/jobs", handler.createJob)
		secured.GET("/jobs/:id", handler.getJob)
		secured.POST("/jobs/:id/clone", handler.cloneJob)
		secured.GET("/jobs/:id/monitor", handler.getJobMonitor)
		secured.GET("/jobs/:id/flink-summary", handler.getJobFlinkSummary)
		secured.GET("/jobs/:id/runs", handler.getJobRuns)
		secured.GET("/jobs/:id/runtime-logs", handler.jobRuntimeLogs)
		secured.POST("/jobs/:id/ai-diagnosis", handler.diagnoseJob)
		secured.POST("/jobs/:id/ai-diagnosis/stream", handler.streamDiagnoseJob)
		secured.POST("/jobs/:id/runtime-logs/ai-analysis", handler.analyzeJobRuntimeLogs)
		secured.POST("/jobs/:id/runtime-logs/ai-analysis/stream", handler.streamJobRuntimeLogAnalysis)
		secured.GET("/jobs/:id/dashboard", handler.proxyJobDashboard)
		secured.GET("/jobs/:id/dashboard/*proxyPath", handler.proxyJobDashboard)
		secured.GET("/jobs/:id/grafana-embed-url", handler.getJobGrafanaEmbedURL)
		secured.DELETE("/jobs/:id", handler.deleteJob)
		secured.PUT("/jobs/:id", handler.updateJob)
		secured.PUT("/jobs/:id/artifacts", handler.updateJobArtifacts)
		secured.POST("/jobs/:id/resource-scale/plan", handler.planJobResourceScale)
		secured.POST("/jobs/:id/resource-scale/apply", handler.applyJobResourceScale)
		secured.POST("/jobs/:id/flink-sql/ai/chat", handler.flinkSQLAgentChat)
		secured.POST("/jobs/:id/flink-sql/plan", handler.planFlinkSQL)
		secured.POST("/jobs/:id/flink-sql/publish", handler.publishFlinkSQL)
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

		secured.GET("/ai/console/conversations", handler.listDSHConsoleConversations)
		secured.POST("/ai/console/conversations", handler.createDSHConsoleConversation)
		secured.DELETE("/ai/console/conversations/:id", handler.deleteDSHConsoleConversation)
		secured.GET("/ai/console/conversations/:id/messages", handler.listDSHConsoleMessages)
		secured.GET("/ai/console/conversations/:id/tools", handler.listDSHConsoleTools)
		secured.POST("/ai/console/conversations/:id/messages", handler.addDSHConsoleMessage)
		secured.POST("/ai/console/conversations/:id/tools", handler.upsertDSHConsoleTool)
		secured.POST("/ai/console/chat/stream", handler.streamDSHConsole)
		secured.POST("/ai/console/permissions", handler.resolveDSHConsolePermission)
		secured.POST("/ai/console/chat/cancel", handler.cancelDSHConsoleChat)
		secured.GET("/ai/console/artifacts/:id/preview", handler.previewConsoleArtifact)
		secured.GET("/ai/console/artifacts/:id/download", handler.downloadConsoleArtifact)
		secured.POST("/ai/console/questions", handler.answerDSHConsoleQuestion)
	}

	router.GET(openAPISpecPath, serveOpenAPISpec)
	router.GET(swaggerUIPath, serveSwaggerUI)
	return router
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Tenant-ID, Idempotency-Key")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Expose-Headers", requestIDHeader)
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
