package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) getKafkaTableSchema(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	result, err := h.sources.GetKafkaTableSchema(
		c.Request.Context(),
		authContext,
		c.Param("id"),
		c.Param("tableId"),
	)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, result)
}
