package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

// sqlDraftGenerator keeps the HTTP layer testable without a database-backed
// JobService while still delegating auth/tenant resolution to the service.
type sqlDraftGenerator interface {
	BuildSQLDraft(auth service.AuthContext, input service.SQLDraftInput) (service.SQLDraft, error)
}

func (h *Handler) createJobSQLDraft(c *gin.Context) {
	handleJobSQLDraft(c, h.jobs)
}

func handleJobSQLDraft(c *gin.Context, jobs sqlDraftGenerator) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}

	var input service.SQLDraftInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}

	draft, err := jobs.BuildSQLDraft(authContext, input)
	if err != nil {
		var validationErr *service.SQLDraftValidationError
		if errors.As(err, &validationErr) {
			writeError(c, http.StatusBadRequest, err)
			return
		}
		writeError(c, statusForError(err), err)
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, draft)
}
