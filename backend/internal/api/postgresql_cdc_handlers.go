package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) postgreSQLCDCCapability(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	c.JSON(http.StatusOK, h.jobs.PostgreSQLCDCCapability(authContext))
}
