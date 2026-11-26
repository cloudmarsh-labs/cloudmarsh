package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) listTrinoQueryQueue(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if h.trinoQueryQueue == nil {
		writeError(c, http.StatusServiceUnavailable, service.ErrTrinoQueryQueueUnavailable)
		return
	}
	overview := h.trinoQueryQueue.OverviewFor(authContext)
	if limit, parseErr := strconv.Atoi(c.Query("limit")); parseErr == nil && limit > 0 && len(overview.Recent) > limit {
		overview.Recent = overview.Recent[:limit]
	}
	c.JSON(http.StatusOK, overview)
}

func (h *Handler) submitTrinoQueryQueue(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if h.trinoQueryQueue == nil {
		writeError(c, http.StatusServiceUnavailable, service.ErrTrinoQueryQueueUnavailable)
		return
	}
	if group := strings.TrimSpace(c.Query("group")); group != "" && !h.trinoQueryQueue.HasGroup(group) {
		writeError(c, http.StatusBadRequest, service.ErrTrinoQueryResourceUnavailable)
		return
	}
	var input service.TrinoQuerySubmitInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	entry, err := h.trinoQueryQueue.Submit(authContext, input)
	if err != nil {
		writeTrinoQueueError(c, err)
		return
	}
	c.JSON(http.StatusOK, entry)
}

func (h *Handler) getTrinoQueryQueueEntry(c *gin.Context) {
	h.withTrinoQueueEntry(c, func(queue *service.TrinoQueryQueue, authContext service.AuthContext) (any, error) {
		return queue.Entry(c.Param("id"), authContext)
	})
}

func (h *Handler) getTrinoQueryQueueResult(c *gin.Context) {
	h.withTrinoQueueEntry(c, func(queue *service.TrinoQueryQueue, authContext service.AuthContext) (any, error) {
		return queue.Result(c.Param("id"), authContext)
	})
}

func (h *Handler) cancelTrinoQueryQueueEntry(c *gin.Context) {
	h.withTrinoQueueEntry(c, func(queue *service.TrinoQueryQueue, authContext service.AuthContext) (any, error) {
		return queue.Cancel(c.Param("id"), authContext)
	})
}

func (h *Handler) withTrinoQueueEntry(c *gin.Context, action func(*service.TrinoQueryQueue, service.AuthContext) (any, error)) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if h.trinoQueryQueue == nil {
		writeError(c, http.StatusServiceUnavailable, service.ErrTrinoQueryQueueUnavailable)
		return
	}
	result, err := action(h.trinoQueryQueue, authContext)
	if err != nil {
		writeTrinoQueueError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func writeTrinoQueueError(c *gin.Context, err error) {
	status := http.StatusBadGateway
	switch {
	case errors.Is(err, service.ErrTrinoQueryQueueForbidden):
		status = http.StatusForbidden
	case errors.Is(err, service.ErrTrinoQueryQueueNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrTrinoQueryQueueInvalid), errors.Is(err, service.ErrTrinoQueryResourceUnavailable):
		status = http.StatusBadRequest
	case errors.Is(err, service.ErrTrinoQueryQueueUnavailable):
		status = http.StatusServiceUnavailable
	case errors.Is(err, service.ErrTrinoQueryQueueNotFinished), errors.Is(err, service.ErrTrinoQueryQueueFailed):
		status = http.StatusConflict
	default:
		message := err.Error()
		if message == "SQL 不能为空" || message == "SQL 工作台当前只允许查询语句" || containsAny(message, "暂不支持 SQL 操作", "无法识别", "只允许访问 Trino Catalog") {
			status = http.StatusBadRequest
		} else if containsAny(message, "无权执行") {
			status = http.StatusForbidden
		} else if containsAny(message, "Trino 查询未配置") {
			status = http.StatusServiceUnavailable
		}
	}
	writeError(c, status, err)
}

func containsAny(value string, parts ...string) bool {
	for _, part := range parts {
		if strings.Contains(value, part) {
			return true
		}
	}
	return false
}
