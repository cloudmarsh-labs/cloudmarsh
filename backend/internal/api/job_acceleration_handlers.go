package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) getJobAcceleration(c *gin.Context) {
	if h.jobAcceleration == nil {
		writeError(c, http.StatusServiceUnavailable, errors.New("任务加速服务未初始化"))
		return
	}

	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	detail, err := h.jobAcceleration.Get(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForJobAccelerationError(err), err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *Handler) previewJobAcceleration(c *gin.Context) {
	if h.jobAcceleration == nil {
		writeError(c, http.StatusServiceUnavailable, errors.New("任务加速服务未初始化"))
		return
	}

	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.JobAccelerationConfig
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	preview, err := h.jobAcceleration.Preview(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForJobAccelerationError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) updateJobAcceleration(c *gin.Context) {
	if h.jobAcceleration == nil {
		writeError(c, http.StatusServiceUnavailable, errors.New("任务加速服务未初始化"))
		return
	}

	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.JobAccelerationConfig
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	detail, err := h.jobAcceleration.Update(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForJobAccelerationError(err), err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *Handler) updateJobAccelerationArtifacts(c *gin.Context) {
	if h.jobAcceleration == nil {
		writeError(c, http.StatusServiceUnavailable, errors.New("任务加速服务未初始化"))
		return
	}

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

	preview, err := h.jobAcceleration.UpdateArtifacts(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForJobAccelerationError(err), err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *Handler) applyJobAcceleration(c *gin.Context) {
	if h.jobAcceleration == nil {
		writeError(c, http.StatusServiceUnavailable, errors.New("任务加速服务未初始化"))
		return
	}

	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	detail, err := h.jobAcceleration.Apply(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForJobAccelerationError(err), err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func statusForJobAccelerationError(err error) int {
	if err == nil {
		return http.StatusInternalServerError
	}

	status := statusForError(err)
	if status != http.StatusBadGateway {
		return status
	}

	message := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.Contains(message, "未初始化"),
		strings.Contains(message, "service unavailable"):
		return http.StatusServiceUnavailable
	case strings.Contains(message, "ttl"),
		strings.Contains(message, "version"),
		strings.Contains(message, "版本字段"),
		strings.Contains(message, "clickhouse"),
		strings.Contains(message, "cluster"),
		strings.Contains(message, "不合法"),
		strings.Contains(message, "不支持"),
		strings.Contains(message, "only"),
		strings.Contains(message, "lakehouse"):
		return http.StatusBadRequest
	default:
		return status
	}
}
