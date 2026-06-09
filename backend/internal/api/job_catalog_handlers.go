package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) listLakehouseCatalogTables(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	tables, err := h.sources.ListLakehouseCatalogTables(authContext)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, tables)
}
