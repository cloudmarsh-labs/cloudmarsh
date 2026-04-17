package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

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

func (h *Handler) me(c *gin.Context) {
	userID, ok := c.Get(currentUserIDKey)
	if !ok {
		writeError(c, http.StatusUnauthorized, errors.New("未登录或登录已失效"))
		return
	}

	user, err := h.auth.CurrentUser(userID.(string))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, user)
}

func (h *Handler) dashboard(c *gin.Context) {
	summary, err := h.repo.DashboardSummary()
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) listSources(c *gin.Context) {
	sources, err := h.sources.List()
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, sources)
}

func (h *Handler) createSource(c *gin.Context) {
	var input service.CreateSourceInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	source, err := h.sources.Create(input)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, source)
}

func (h *Handler) updateSource(c *gin.Context) {
	var input service.UpdateSourceInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	source, err := h.sources.Update(c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, source)
}

func (h *Handler) deleteSource(c *gin.Context) {
	if err := h.sources.Delete(c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) testSource(c *gin.Context) {
	source, err := h.sources.Test(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, source)
}

func (h *Handler) discoverSource(c *gin.Context) {
	tables, err := h.sources.Discover(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, tables)
}

func (h *Handler) listSourceTables(c *gin.Context) {
	tables, err := h.sources.ListTables(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, tables)
}

func (h *Handler) listJobs(c *gin.Context) {
	jobs, err := h.jobs.List()
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, jobs)
}

func (h *Handler) listJobMonitors(c *gin.Context) {
	monitors, err := h.jobs.Monitors()
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, monitors)
}

func (h *Handler) createJob(c *gin.Context) {
	var input service.CreateJobInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	job, err := h.jobs.Create(input)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, job)
}

func (h *Handler) updateJob(c *gin.Context) {
	var input service.UpdateJobInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	job, err := h.jobs.Update(c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *Handler) getJob(c *gin.Context) {
	job, err := h.jobs.Get(c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *Handler) getJobMonitor(c *gin.Context) {
	monitor, err := h.jobs.Monitor(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, monitor)
}

func (h *Handler) deleteJob(c *gin.Context) {
	if err := h.jobs.Delete(c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) jobRuntimeLogs(c *gin.Context) {
	logs, err := h.jobs.RuntimeLogs(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, logs)
}

func (h *Handler) proxyJobDashboard(c *gin.Context) {
	proxyPath := c.Param("proxyPath")
	if proxyPath == "" {
		proxyPath = "/"
	}
	if err := h.jobs.ProxyDashboard(c.Param("id"), proxyPath, c.Writer, c.Request); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
}

func (h *Handler) updateJobArtifacts(c *gin.Context) {
	var input service.UpdateJobArtifactsInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	preview, err := h.jobs.UpdateArtifacts(c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) resetJobArtifacts(c *gin.Context) {
	preview, err := h.jobs.ResetArtifacts(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) generateJobAISQL(c *gin.Context) {
	suggestion, err := h.jobs.GenerateAISQLSuggestion(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, suggestion)
}

func (h *Handler) applyJobAISQL(c *gin.Context) {
	var input service.ApplyAISQLInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	preview, err := h.jobs.ApplyAISQL(c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) previewJob(c *gin.Context) {
	preview, err := h.jobs.Preview(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) releaseJob(c *gin.Context) {
	release, err := h.jobs.Release(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, release)
}

func (h *Handler) syncJobSchedule(c *gin.Context) {
	preview, err := h.jobs.SyncSchedule(c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) deleteJobRuntime(c *gin.Context) {
	if err := h.jobs.DeleteRuntime(c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listJobReleases(c *gin.Context) {
	releases, err := h.jobs.Releases(c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, err)
		return
	}
	c.JSON(http.StatusOK, releases)
}

func (h *Handler) rollbackJobRelease(c *gin.Context) {
	release, err := h.jobs.RollbackRelease(c.Param("id"), c.Param("releaseId"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, release)
}

func (h *Handler) deleteJobRelease(c *gin.Context) {
	if err := h.jobs.DeleteRelease(c.Param("id"), c.Param("releaseId")); err != nil {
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
