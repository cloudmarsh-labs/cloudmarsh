package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) amoroCatalogs(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.Catalogs(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroDatabases(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.Databases(c.Request.Context(), c.Param("catalog"))
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroTables(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.Tables(c.Request.Context(), c.Param("catalog"), c.Param("db"))
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroOptimizerGroups(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.OptimizerGroups(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroOverview(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.Overview(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func writeAmoroError(c *gin.Context, err error) {
	message := strings.ToLower(err.Error())
	status := statusForError(err)
	switch {
	case strings.Contains(message, "未配置") || strings.Contains(message, "not implemented"):
		status = http.StatusNotImplemented
	case strings.Contains(message, "权限不足") || strings.Contains(message, "仅超级管理员"):
		status = http.StatusForbidden
	case strings.Contains(message, "当前不能删除"):
		status = http.StatusConflict
	case strings.Contains(message, "不能为空") || strings.Contains(message, "无效") ||
		strings.Contains(message, "不在当前配置范围") || strings.Contains(message, "分页参数") ||
		strings.Contains(message, "并发度"):
		status = http.StatusBadRequest
	}
	writeError(c, status, err)
}

func authorizeAmoroWrite(c *gin.Context) bool {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return false
	}
	if err := service.AuthorizeAmoroWrite(authContext); err != nil {
		writeError(c, http.StatusForbidden, err)
		return false
	}
	return true
}

func amoroPageParams(c *gin.Context) (int, int, error) {
	page := 1
	pageSize := 20
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, errors.New("Amoro 分页参数 page 无效")
		}
		page = parsed
	}
	if raw := strings.TrimSpace(c.Query("pageSize")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, errors.New("Amoro 分页参数 pageSize 无效")
		}
		pageSize = parsed
	}
	if page < 1 {
		return 0, 0, errors.New("Amoro 分页参数 page 无效")
	}
	if pageSize < 1 || pageSize > 500 {
		return 0, 0, errors.New("Amoro 分页参数 pageSize 无效")
	}
	return page, pageSize, nil
}

func (h *Handler) amoroOptimizers(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	page, pageSize, err := amoroPageParams(c)
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	result, err := h.amoro.Optimizers(c.Request.Context(), c.Query("group"), page, pageSize)
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

type amoroCreateOptimizerRequest struct {
	OptimizerGroup string `json:"optimizerGroup"`
	Parallelism    int    `json:"parallelism"`
}

func (h *Handler) amoroCreateOptimizer(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	if !authorizeAmoroWrite(c) {
		return
	}
	var request amoroCreateOptimizerRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, errors.New("Amoro 优化器请求参数无效"))
		return
	}
	group := strings.TrimSpace(request.OptimizerGroup)
	if err := h.amoro.CreateOptimizer(c.Request.Context(), group, request.Parallelism); err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{
		"status":         "submitted",
		"optimizerGroup": group,
		"parallelism":    request.Parallelism,
	})
}

func (h *Handler) amoroReleaseOptimizer(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	if !authorizeAmoroWrite(c) {
		return
	}
	if err := h.amoro.ReleaseOptimizer(c.Request.Context(), c.Param("resourceId")); err != nil {
		writeAmoroError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) amoroOptimizingProcesses(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	page, pageSize, err := amoroPageParams(c)
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	result, err := h.amoro.OptimizingProcesses(
		c.Request.Context(),
		c.Query("catalog"),
		c.Query("database"),
		c.Query("table"),
		page,
		pageSize,
	)
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroOptimizingTasks(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	page, pageSize, err := amoroPageParams(c)
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	result, err := h.amoro.OptimizingTasks(
		c.Request.Context(),
		c.Query("catalog"),
		c.Query("database"),
		c.Query("table"),
		c.Query("processId"),
		page,
		pageSize,
	)
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroOptimizerContainers(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.OptimizerContainers(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

type amoroGroupMutationRequest struct {
	Name       string            `json:"name"`
	Container  string            `json:"container"`
	Properties map[string]string `json:"properties"`
}

func (h *Handler) amoroCreateOptimizerGroup(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	if !authorizeAmoroWrite(c) {
		return
	}
	var request amoroGroupMutationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, errors.New("Amoro 优化组请求参数无效"))
		return
	}
	if err := h.amoro.CreateOptimizerGroup(c.Request.Context(), service.AmoroGroupMutation{Name: request.Name, Container: request.Container, Properties: request.Properties}); err != nil {
		writeAmoroError(c, err)
		return
	}
	groups, err := h.amoro.OptimizerGroups(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	for _, group := range groups {
		if group.Name == strings.TrimSpace(request.Name) {
			c.JSON(http.StatusOK, group)
			return
		}
	}
	c.JSON(http.StatusCreated, gin.H{"name": strings.TrimSpace(request.Name), "container": strings.TrimSpace(request.Container)})
}

func (h *Handler) amoroUpdateOptimizerGroup(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	if !authorizeAmoroWrite(c) {
		return
	}
	var request amoroGroupMutationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, errors.New("Amoro 优化组请求参数无效"))
		return
	}
	if strings.TrimSpace(request.Name) == "" {
		request.Name = amoroGroupName(c.Param("id"))
	}
	if err := h.amoro.UpdateOptimizerGroup(c.Request.Context(), service.AmoroGroupMutation{Name: request.Name, Container: request.Container, Properties: request.Properties}); err != nil {
		writeAmoroError(c, err)
		return
	}
	groups, err := h.amoro.OptimizerGroups(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	for _, group := range groups {
		if group.Name == strings.TrimSpace(request.Name) {
			c.JSON(http.StatusOK, group)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"name": strings.TrimSpace(request.Name), "container": strings.TrimSpace(request.Container)})
}

func (h *Handler) amoroDeleteOptimizerGroup(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	if !authorizeAmoroWrite(c) {
		return
	}
	if err := h.amoro.DeleteOptimizerGroup(c.Request.Context(), amoroGroupName(c.Param("id"))); err != nil {
		writeAmoroError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func amoroGroupName(id string) string {
	id = strings.TrimSpace(id)
	return strings.TrimPrefix(id, "amoro-group-")
}
