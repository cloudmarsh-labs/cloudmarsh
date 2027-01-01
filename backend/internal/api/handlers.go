package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) login(c *gin.Context) {
	var input service.LoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	result, err := h.auth.Login(input)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) agentToken(c *gin.Context) {
	if strings.TrimSpace(c.PostForm("grant_type")) != "client_credentials" {
		writeError(c, http.StatusBadRequest, errors.New("unsupported grant_type"))
		return
	}
	clientID := strings.TrimSpace(c.PostForm("client_id"))
	clientSecret := strings.TrimSpace(c.PostForm("client_secret"))
	result, err := h.auth.IssueAgentToken(clientID, clientSecret)
	if err != nil {
		status := http.StatusUnauthorized
		if strings.Contains(err.Error(), "not configured") {
			status = http.StatusServiceUnavailable
		}
		writeError(c, status, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(http.StatusOK, result)
}

func (h *Handler) trinoJWKS(c *gin.Context) {
	keys, err := h.auth.TrinoJWKS()
	if err != nil {
		writeError(c, http.StatusServiceUnavailable, err)
		return
	}
	c.Header("Content-Type", "application/json")
	c.Header("Cache-Control", "public, max-age=300")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/json", keys)
}

func (h *Handler) trinoToken(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	result, err := h.auth.IssueTrinoToken(authContext)
	if err != nil {
		writeError(c, http.StatusServiceUnavailable, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(http.StatusOK, result)
}

func (h *Handler) me(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	c.JSON(http.StatusOK, authContext)
}

func (h *Handler) dashboard(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	summary, err := h.repo.DashboardSummary(authContext.CurrentTenantID)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) dashboardRunTrend(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	days := queryInt(c, "days", 7)
	trend, err := h.repo.DashboardRunTrend(authContext.CurrentTenantID, days)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, trend)
}

func (h *Handler) listSources(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	sources, err := h.sources.List(authContext)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, sources)
}

func (h *Handler) getSource(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	source, err := h.sources.Get(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, source)
}

func (h *Handler) createSource(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.CreateSourceInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	source, err := h.sources.Create(authContext, input)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, source)
}

func (h *Handler) uploadExcelSource(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		writeError(c, http.StatusBadRequest, errors.New("请上传 Excel 文件"))
		return
	}
	opened, err := file.Open()
	if err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	defer opened.Close()

	result, err := h.sources.UploadExcel(authContext, file.Filename, opened)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *Handler) updateSource(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.UpdateSourceInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	source, err := h.sources.Update(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, source)
}

func (h *Handler) deleteSource(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	if err := h.sources.Delete(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) testSource(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	source, err := h.sources.Test(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, source)
}

func (h *Handler) discoverSource(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.DiscoverSourceInput
	if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	tables, err := h.sources.Discover(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, service.DiscoverSourceResult{DiscoveredCount: len(tables)})
}

func (h *Handler) listSourceTables(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	result, err := h.sources.ListTablesPage(
		authContext,
		c.Param("id"),
		queryInt(c, "page", 1),
		queryInt(c, "pageSize", 20),
		service.SourceTablePageFilter{
			Query:    c.Query("query"),
			Database: c.Query("database"),
		},
	)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) listJobs(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	jobs, err := h.jobs.List(authContext)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, jobs)
}

func (h *Handler) listJobsPage(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	page := queryInt(c, "page", 1)
	pageSize := queryInt(c, "pageSize", 20)
	result, err := h.jobs.ListPage(authContext, page, pageSize, service.JobPageFilter{
		Query:                 c.Query("query"),
		SyncMode:              domain.SyncMode(c.Query("syncMode")),
		LastRunStatus:         domain.JobRunStatus(c.Query("lastRunStatus")),
		IncludeBackfillClones: queryBool(c.Query("includeBackfillClones")),
	})
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func queryInt(c *gin.Context, key string, fallback int) int {
	value := strings.TrimSpace(c.Query(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func (h *Handler) listUsableSources(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	sources, err := h.sources.ListUsable(authContext)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, sources)
}

func (h *Handler) listUsableSourceTables(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	tables, err := h.sources.ListUsableTables(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, tables)
}

func (h *Handler) getUsableSourceTable(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	table, err := h.sources.GetUsableTable(authContext, c.Param("id"), c.Param("tableId"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, table)
}

func (h *Handler) listJobMonitors(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	monitors, err := h.jobs.Monitors(authContext)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, monitors)
}

func (h *Handler) createJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.CreateJobInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	job, err := h.jobs.Create(authContext, input)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, job)
}

func (h *Handler) cloneJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.CloneJobInput
	if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	job, err := h.jobs.Clone(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusCreated, job)
}

func (h *Handler) updateJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.UpdateJobInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	job, err := h.jobs.Update(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *Handler) getJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	job, err := h.jobs.Get(authContext, c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *Handler) getJobGrafanaEmbedURL(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if h.grafana == nil || !h.grafana.Enabled() {
		writeError(c, http.StatusServiceUnavailable, errors.New("Grafana JWT SSO 未配置"))
		return
	}

	job, err := h.jobs.Get(authContext, c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, err)
		return
	}

	embed, err := h.grafana.BuildURL(authContext, job)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, embed)
}

func (h *Handler) getJobMonitor(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	monitor, err := h.jobs.Monitor(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, monitor)
}

func (h *Handler) getJobFlinkSummary(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	summary, err := h.jobs.FlinkSummary(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) getJobRuns(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	overview, err := h.jobs.RunOverview(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, overview)
}

func (h *Handler) deleteJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	if err := h.jobs.Delete(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) jobRuntimeLogs(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	logs, err := h.jobs.RuntimeLogs(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, logs)
}

func (h *Handler) analyzeJobRuntimeLogs(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.AnalyzeRuntimeLogsInput
	if err := c.ShouldBindJSON(&input); err != nil && err.Error() != "EOF" {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	analysis, err := h.jobs.AnalyzeRuntimeLogs(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, analysis)
}

func (h *Handler) diagnoseJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.AnalyzeRuntimeLogsInput
	if err := c.ShouldBindJSON(&input); err != nil && err.Error() != "EOF" {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	analysis, err := h.jobs.DiagnoseTask(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, analysis)
}

func (h *Handler) streamDiagnoseJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.AnalyzeRuntimeLogsInput
	if err := c.ShouldBindJSON(&input); err != nil && err.Error() != "EOF" {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		writeError(c, http.StatusInternalServerError, errors.New("streaming not supported"))
		return
	}

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	err = h.jobs.StreamDiagnoseTask(c.Request.Context(), authContext, c.Param("id"), input, c.Writer, flusher.Flush)
	if err == nil {
		return
	}

	if !c.Writer.Written() {
		writeError(c, statusForError(err), err)
		return
	}

	_, _ = c.Writer.Write([]byte("\n\n[AI 诊断中断]\n" + strings.TrimSpace(err.Error())))
	flusher.Flush()
}

func (h *Handler) streamJobRuntimeLogAnalysis(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.AnalyzeRuntimeLogsInput
	if err := c.ShouldBindJSON(&input); err != nil && err.Error() != "EOF" {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		writeError(c, http.StatusInternalServerError, errors.New("streaming not supported"))
		return
	}

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	err = h.jobs.StreamRuntimeLogAnalysis(c.Request.Context(), authContext, c.Param("id"), input, c.Writer, flusher.Flush)
	if err == nil {
		return
	}

	if !c.Writer.Written() {
		writeError(c, statusForError(err), err)
		return
	}

	_, _ = c.Writer.Write([]byte("\n\n[AI 分析中断]\n" + strings.TrimSpace(err.Error())))
	flusher.Flush()
}

func (h *Handler) proxyJobDashboard(c *gin.Context) {
	proxyPath := c.Param("proxyPath")
	if proxyPath == "" {
		proxyPath = "/"
	}
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	if err := h.jobs.ProxyDashboard(authContext, c.Param("id"), proxyPath, c.Writer, c.Request); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
}

func (h *Handler) updateJobArtifacts(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.UpdateJobArtifactsInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	preview, err := h.jobs.UpdateArtifacts(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) resetJobArtifacts(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.ResetJobArtifactsInput
	if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	preview, err := h.jobs.ResetArtifacts(authContext, c.Param("id"), input.ExpectedUpdatedAt)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) generateJobAISQL(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.GenerateAISQLInput
	if err := c.ShouldBindJSON(&input); err != nil && err.Error() != "EOF" {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	suggestion, err := h.jobs.GenerateAISQLSuggestion(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, suggestion)
}

func (h *Handler) applyJobAISQL(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.ApplyAISQLInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	preview, err := h.jobs.ApplyAISQL(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) previewJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	preview, err := h.jobs.Preview(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) releaseJob(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input struct {
		ExpectedUpdatedAt string `json:"expectedUpdatedAt"`
	}
	if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	release, err := h.jobs.ReleaseWithExpected(authContext, c.Param("id"), input.ExpectedUpdatedAt)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, release)
}

func (h *Handler) syncJobSchedule(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	preview, err := h.jobs.SyncSchedule(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) deleteJobRuntime(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	if err := h.jobs.DeleteRuntime(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listJobReleases(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	releases, err := h.jobs.Releases(authContext, c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, err)
		return
	}
	c.JSON(http.StatusOK, releases)
}

func (h *Handler) rollbackJobRelease(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	release, err := h.jobs.RollbackRelease(authContext, c.Param("id"), c.Param("releaseId"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, release)
}

func (h *Handler) deleteJobRelease(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	if err := h.jobs.DeleteRelease(authContext, c.Param("id"), c.Param("releaseId")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeError(c *gin.Context, status int, err error) {
	c.JSON(status, gin.H{"error": err.Error()})
}

func statusForError(err error) int {
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "not found") {
		return http.StatusNotFound
	}
	if strings.Contains(message, "kubernetes client unavailable") {
		return http.StatusServiceUnavailable
	}
	if strings.Contains(message, "ai sql 服务未启用") || strings.Contains(message, "ai sql 生成未配置") || strings.Contains(message, "ai service returned") {
		return http.StatusServiceUnavailable
	}
	if strings.Contains(message, "ai sql 草稿为空") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "cron 表达式") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "克隆任务名") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "excel") || strings.Contains(message, ".xlsx") || strings.Contains(message, "上传") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "dag") || strings.Contains(message, "独立调度") || strings.Contains(message, "同一个同步任务") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "版本冲突") || strings.Contains(message, "只读预览") {
		return http.StatusConflict
	}
	if strings.Contains(message, "creationpurpose") || strings.Contains(message, "expectedupdatedat") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "权限不足") || strings.Contains(message, "无权") || strings.Contains(message, "只能管理当前租户内的成员") || strings.Contains(message, "权限组不属于当前租户") || strings.Contains(message, "权限组不属于用户已分配的租户") {
		return http.StatusForbidden
	}
	if strings.Contains(message, "包含不存在的权限组") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "当前账号尚未分配租户") || strings.Contains(message, "当前租户不可用") || strings.Contains(message, "当前账号没有可用租户") {
		return http.StatusForbidden
	}
	if strings.Contains(message, "不能为空") || strings.Contains(message, "请至少分配一个租户") || strings.Contains(message, "密码") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "用户名已存在") || strings.Contains(message, "租户下仍有成员或资源") || strings.Contains(message, "内置租户不允许删除") {
		return http.StatusConflict
	}
	if strings.Contains(message, "duplicate key") || strings.Contains(message, "unique constraint") || strings.Contains(message, "权限组名称已存在") {
		return http.StatusConflict
	}
	if strings.Contains(message, "任务仍有运行资源") || strings.Contains(message, "状态变为 paused") {
		return http.StatusConflict
	}
	if strings.Contains(message, "未找到运行中的 flink pod") {
		return http.StatusNotFound
	}
	if strings.Contains(message, "unsupported resource kind") || strings.Contains(message, "cronjob yaml is empty") {
		return http.StatusBadRequest
	}
	if strings.Contains(message, "remove related jobs before deleting") || strings.Contains(message, "sync job") {
		return http.StatusConflict
	}
	return http.StatusBadGateway
}
