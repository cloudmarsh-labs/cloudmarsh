package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) amoroCatalogs(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.Catalogs(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroDatabases(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.Databases(c.Request.Context(), c.Param("catalog"))
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroTables(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.Tables(c.Request.Context(), c.Param("catalog"), c.Param("db"))
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroOptimizerGroups(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.OptimizerGroups(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) amoroOverview(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.Overview(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func writeAmoroError(c *gin.Context, err error) {
	status := statusForError(err)
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "未配置") || strings.Contains(message, "not implemented") {
		status = http.StatusNotImplemented
	}
	writeError(c, status, err)
}

func (h *Handler) amoroOptimizerContainers(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	result, err := h.amoro.OptimizerContainers(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

type amoroGroupMutationRequest struct {
	Name       string            `json:"name"`
	Container  string            `json:"container"`
	Properties map[string]string `json:"properties"`
}

func (h *Handler) amoroCreateOptimizerGroup(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	var request amoroGroupMutationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	if err := h.amoro.CreateOptimizerGroup(c.Request.Context(), service.AmoroGroupMutation{Name: request.Name, Container: request.Container, Properties: request.Properties}); err != nil {
		writeAmoroError(c, err)
		return
	}
	groups, err := h.amoro.OptimizerGroups(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	for _, group := range groups {
		if group.Name == strings.TrimSpace(request.Name) {
			c.JSON(http.StatusOK, group)
			return
		}
	}
	c.JSON(http.StatusCreated, gin.H{"name": strings.TrimSpace(request.Name), "container": strings.TrimSpace(request.Container)})
}

func (h *Handler) amoroUpdateOptimizerGroup(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	var request amoroGroupMutationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(request.Name) == "" {
		request.Name = amoroGroupName(c.Param("id"))
	}
	if err := h.amoro.UpdateOptimizerGroup(c.Request.Context(), service.AmoroGroupMutation{Name: request.Name, Container: request.Container, Properties: request.Properties}); err != nil {
		writeAmoroError(c, err)
		return
	}
	groups, err := h.amoro.OptimizerGroups(c.Request.Context())
	if err != nil {
		writeAmoroError(c, err)
		return
	}
	for _, group := range groups {
		if group.Name == strings.TrimSpace(request.Name) {
			c.JSON(http.StatusOK, group)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"name": strings.TrimSpace(request.Name), "container": strings.TrimSpace(request.Container)})
}

func (h *Handler) amoroDeleteOptimizerGroup(c *gin.Context) {
	if h.amoro == nil {
		writeError(c, http.StatusNotImplemented, errors.New("Amoro proxy 未配置"))
		return
	}
	if err := h.amoro.DeleteOptimizerGroup(c.Request.Context(), amoroGroupName(c.Param("id"))); err != nil {
		writeAmoroError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func amoroGroupName(id string) string {
	id = strings.TrimSpace(id)
	return strings.TrimPrefix(id, "amoro-group-")
}
