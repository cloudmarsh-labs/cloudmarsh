package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) lineageMap(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	depth, _ := strconv.Atoi(c.DefaultQuery("depth", "2"))
	result, err := h.lineage.Map(authContext, service.LineageMapQuery{
		Mode:         c.Query("mode"),
		Scope:        c.Query("scope"),
		NodeID:       c.Query("nodeId"),
		Query:        c.Query("q"),
		Depth:        depth,
		ForceRefresh: c.Query("refresh") == "true",
	})
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
