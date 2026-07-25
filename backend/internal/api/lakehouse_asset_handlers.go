package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) listLakehouseAssets(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	result, err := h.lakehouseAssets.List(authContext, service.LakehouseAssetListFilter{
		Query:      firstLakehouseAssetQueryValue(c.Query("keyword"), c.Query("query")),
		Quality:    service.LakehouseAssetQuality(c.Query("quality")),
		SourceMode: c.Query("sourceMode"),
		Partition:  c.Query("partition"),
		Page:       queryInt(c, "page", 1),
		PageSize:   queryInt(c, "pageSize", 20),
		Refresh:    queryBool(c.Query("refresh")),
	})
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) getLakehouseAssetOverview(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	result, err := h.lakehouseAssets.Overview(authContext, queryBool(c.Query("refresh")))
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) getLakehouseAsset(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	assetID := strings.TrimSpace(c.Param("id"))

	var detail service.LakehouseAssetDetail
	switch {
	case assetID != "":
		detail, err = h.lakehouseAssets.Get(authContext, assetID)
	case strings.TrimSpace(c.Query("catalog")) != "" && strings.TrimSpace(c.Query("database")) != "" && strings.TrimSpace(c.Query("table")) != "":
		detail, err = h.lakehouseAssets.GetByTable(authContext, c.Query("catalog"), c.Query("database"), c.Query("table"))
	default:
		writeError(c, http.StatusBadRequest, errors.New("missing lakehouse asset id"))
		return
	}
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}

	c.JSON(http.StatusOK, detail)
}

func (h *Handler) updateLakehouseAssetAcceleration(c *gin.Context) {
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

	detail, err := h.jobAcceleration.UpsertForAsset(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForJobAccelerationError(err), err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func firstLakehouseAssetQueryValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func queryBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "y", "on":
		return true
	default:
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		return err == nil && parsed
	}
}
