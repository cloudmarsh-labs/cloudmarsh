package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) getLakehouseCatalog(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	catalog, err := h.sources.GetLakehouseCatalog(authContext)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, catalog)
}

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

func (h *Handler) getLakehouseTableStructure(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	structure, err := h.sources.GetLakehouseTableStructure(
		authContext,
		c.Query("catalog"),
		c.Query("database"),
		c.Query("table"),
	)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, structure)
}
