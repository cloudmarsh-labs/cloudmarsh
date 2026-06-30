package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) listBackfillSensors(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	result, err := h.backfillSensors.List(authContext, queryInt(c, "page", 1), queryInt(c, "pageSize", 20), service.BackfillSensorFilter{
		Query:  c.Query("query"),
		Status: domain.BackfillSensorStatus(c.Query("status")),
	})
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) getBackfillSensor(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	rule, err := h.backfillSensors.Get(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, rule)
}

func (h *Handler) createBackfillSensor(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input service.BackfillSensorUpsertInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	rule, err := h.backfillSensors.Create(authContext, input)
	if err != nil {
		writeError(c, statusForBackfillError(err), err)
		return
	}
	c.JSON(http.StatusCreated, rule)
}

func (h *Handler) updateBackfillSensor(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input service.BackfillSensorUpsertInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	rule, err := h.backfillSensors.Update(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, rule)
}

func (h *Handler) setBackfillSensorStatus(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var payload struct {
		Status domain.BackfillSensorStatus `json:"status"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	rule, err := h.backfillSensors.SetStatus(authContext, c.Param("id"), payload.Status)
	if err != nil {
		writeError(c, statusForBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, rule)
}

func (h *Handler) runBackfillSensor(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	rule, err := h.backfillSensors.RunWithContext(c.Request.Context(), authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, rule)
}

func (h *Handler) listBackfillSensorEvents(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	events, err := h.backfillSensors.ListEvents(authContext, c.Param("id"), queryInt(c, "page", 1), queryInt(c, "pageSize", 20))
	if err != nil {
		writeError(c, statusForBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, events)
}

func (h *Handler) listBackfillSensorTables(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	tables, err := h.backfillSensors.ListTables(authContext, queryInt(c, "page", 1), queryInt(c, "pageSize", 20), service.BackfillSensorTableFilter{
		Query: c.Query("query"),
	})
	if err != nil {
		writeError(c, statusForBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, tables)
}

func (h *Handler) getBackfillSensorTable(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	detail, err := h.backfillSensors.GetTableDetail(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *Handler) listBackfillSensorTriggerTargets(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	triggerType := domain.BackfillSensorTriggerType(c.Query("type"))
	targets, err := h.backfillSensors.ListTriggerTargets(
		authContext,
		triggerType,
		queryInt(c, "page", 1),
		queryInt(c, "pageSize", 20),
		service.BackfillSensorTriggerTargetFilter{Query: c.Query("query")},
	)
	if err != nil {
		writeError(c, statusForBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, targets)
}

func statusForBackfillError(err error) int {
	if err == nil {
		return http.StatusInternalServerError
	}
	status := statusForError(err)
	if status != http.StatusBadGateway {
		return status
	}

	message := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.Contains(message, "not found"):
		return http.StatusNotFound
	case strings.Contains(message, "正在扫描中"),
		strings.Contains(message, "claim 已失效"),
		strings.Contains(message, "等待已有触发结果回写"):
		return http.StatusConflict
	case strings.Contains(message, "未初始化"):
		return http.StatusServiceUnavailable
	case strings.Contains(message, "无效的湖仓表标识"),
		strings.Contains(message, "感知任务状态不合法"),
		strings.Contains(message, "触发对象类型不合法"),
		strings.Contains(message, "业务时间"),
		strings.Contains(message, "时间字段"),
		strings.Contains(message, "时间范围"),
		strings.Contains(message, "时间窗口"),
		strings.Contains(message, "感知范围"),
		strings.Contains(message, "颗粒度"),
		strings.Contains(message, "粒度"),
		strings.Contains(message, "不能为空"),
		strings.Contains(message, "请"),
		strings.Contains(message, "不支持"),
		strings.Contains(message, "不能"),
		strings.Contains(message, "不存在"),
		strings.Contains(message, "缺少"),
		strings.Contains(message, "无法可靠判断"),
		strings.Contains(message, "无法稳定"),
		strings.Contains(message, "精确读取"):
		return http.StatusBadRequest
	default:
		return status
	}
}
