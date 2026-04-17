package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) listTenants(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	tenants, err := h.admin.ListTenants(authContext)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, tenants)
}

func (h *Handler) createTenant(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.CreateTenantInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	tenant, err := h.admin.CreateTenant(authContext, input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusCreated, tenant)
}

func (h *Handler) updateTenant(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.UpdateTenantInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	tenant, err := h.admin.UpdateTenant(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, tenant)
}

func (h *Handler) deleteTenant(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	if err := h.admin.DeleteTenant(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listUsers(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	users, err := h.admin.ListUsers(authContext)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, users)
}

func (h *Handler) createUser(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.CreateUserInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	user, err := h.admin.CreateUser(authContext, input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusCreated, user)
}

func (h *Handler) updateUser(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.UpdateUserInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	user, err := h.admin.UpdateUser(authContext, c.Param("id"), input)
	if err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.JSON(http.StatusOK, user)
}

func (h *Handler) deleteUser(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	if err := h.admin.DeleteUser(authContext, c.Param("id")); err != nil {
		writeError(c, statusForError(err), err)
		return
	}
	c.Status(http.StatusNoContent)
}
