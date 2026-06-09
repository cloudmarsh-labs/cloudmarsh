package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) lineageMap(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	result, err := h.lineage.Map(authContext)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
