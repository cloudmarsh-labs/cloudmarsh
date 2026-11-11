package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) planJobResourceScale(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	result, err := h.jobs.PlanResourceScale(authContext, c.Param("id"))
	if err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) applyJobResourceScale(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	result, err := h.jobs.ApplyResourceScale(authContext, c.Param("id"))
	if err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
