package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
)

const manualBackfillMaxRequestBytes = 128 * 1024

func (h *Handler) listManualBackfillTargets(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	result, err := h.manualBackfills.ListTargets(
		authContext,
		domain.ManualBackfillTargetType(c.Query("type")),
		queryInt(c, "page", 1),
		queryInt(c, "pageSize", 20),
		service.ManualBackfillTargetFilter{Query: c.Query("query")},
	)
	if err != nil {
		writeError(c, statusForManualBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) getManualBackfillTarget(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	target, err := h.manualBackfills.GetTarget(
		authContext,
		domain.ManualBackfillTargetType(c.Param("type")),
		c.Param("id"),
	)
	if err != nil {
		writeError(c, statusForManualBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, target)
}

func (h *Handler) submitManualBackfill(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input service.ManualBackfillSubmitInput
	if err := decodeManualBackfillJSON(c, &input); err != nil {
		status := http.StatusBadRequest
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			status = http.StatusRequestEntityTooLarge
		}
		writeError(c, status, err)
		return
	}
	if strings.TrimSpace(input.RequestKey) == "" {
		input.RequestKey = c.GetHeader("Idempotency-Key")
	}
	batch, err := h.manualBackfills.Submit(authContext, input)
	if err != nil {
		writeError(c, statusForManualBackfillError(err), err)
		return
	}
	c.JSON(http.StatusAccepted, batch)
}

func (h *Handler) listManualBackfills(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	result, err := h.manualBackfills.ListBatches(
		authContext,
		queryInt(c, "page", 1),
		queryInt(c, "pageSize", 20),
		service.ManualBackfillListFilter{
			Status:     domain.ManualBackfillBatchStatus(c.Query("status")),
			TargetType: domain.ManualBackfillTargetType(c.Query("targetType")),
			Query:      c.Query("query"),
		},
	)
	if err != nil {
		writeError(c, statusForManualBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) getManualBackfill(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	result, err := h.manualBackfills.GetBatch(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForManualBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) cancelManualBackfill(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	result, err := h.manualBackfills.Cancel(authContext, c.Param("id"))
	if err != nil {
		writeError(c, statusForManualBackfillError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) deleteManualBackfill(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if err := h.manualBackfills.Delete(authContext, c.Param("id")); err != nil {
		writeError(c, statusForManualBackfillError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func decodeManualBackfillJSON(c *gin.Context, target any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, manualBackfillMaxRequestBytes)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("请求体只能包含一个 JSON 对象")
		}
		return err
	}
	return nil
}

func statusForManualBackfillError(err error) int {
	if err == nil {
		return http.StatusInternalServerError
	}
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.Contains(message, "not found") || strings.Contains(message, "不存在"):
		return http.StatusNotFound
	case strings.Contains(message, "claim 已失效"):
		return http.StatusConflict
	case strings.Contains(message, "不可取消"):
		return http.StatusConflict
	case strings.Contains(message, "幂等键已用于不同请求"):
		return http.StatusConflict
	case strings.Contains(message, "未初始化"):
		return http.StatusServiceUnavailable
	case strings.Contains(message, "kubernetes client unavailable"):
		return http.StatusServiceUnavailable
	case strings.Contains(message, "清理失败"):
		return http.StatusInternalServerError
	default:
		return http.StatusBadRequest
	}
}
