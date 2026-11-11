package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func (h *Handler) planFlinkSQL(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input flinkSQLPublishInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(input.SQL) == "" {
		writeError(c, http.StatusBadRequest, errors.New("SQL 不能为空"))
		return
	}
	plan, err := h.jobs.PlanFlinkSQL(authContext, c.Param("id"), input.SQL)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, plan)
}
