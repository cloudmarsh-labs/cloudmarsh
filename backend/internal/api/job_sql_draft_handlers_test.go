package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
)

type fakeSQLDraftService struct {
	calls    int
	gotAuth  service.AuthContext
	gotInput service.SQLDraftInput
	draft    service.SQLDraft
	err      error
}

func (f *fakeSQLDraftService) BuildSQLDraft(auth service.AuthContext, input service.SQLDraftInput) (service.SQLDraft, error) {
	f.calls++
	f.gotAuth = auth
	f.gotInput = input
	return f.draft, f.err
}

func newSQLDraftTestEngine(jobs sqlDraftGenerator, withAuth bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	if withAuth {
		engine.Use(func(c *gin.Context) {
			c.Set(currentAuthContextKey, service.AuthContext{
				CurrentTenantID: "tenant-a",
				User:            service.AuthUser{ID: "user-a", Username: "alice"},
			})
			c.Next()
		})
	}
	engine.POST("/api/v1/jobs/sql-draft", func(c *gin.Context) {
		handleJobSQLDraft(c, jobs)
	})
	return engine
}

func TestCreateJobSQLDraftHandlerReturnsSQL(t *testing.T) {
	jobs := &fakeSQLDraftService{draft: service.SQLDraft{SQL: "INSERT INTO `orders` SELECT * FROM `src`;"}}
	engine := newSQLDraftTestEngine(jobs, true)

	body := `{
		"sourceId": "source-mysql",
		"sourceTableId": "table-orders",
		"targetSourceId": "__lakehouse__",
		"targetDatabase": "analytics",
		"targetTable": "orders",
		"syncMode": "incremental",
		"incremental": {"enabled": true, "conditions": [{"field": "updated_at"}]},
		"fields": ["id", "name"]
	}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/sql-draft", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response) != 1 || response["sql"] != jobs.draft.SQL {
		t.Fatalf("response = %#v, want exactly {\"sql\": %q}", response, jobs.draft.SQL)
	}

	if jobs.calls != 1 {
		t.Fatalf("BuildSQLDraft calls = %d, want 1", jobs.calls)
	}
	if jobs.gotAuth.CurrentTenantID != "tenant-a" {
		t.Fatalf("auth tenant = %q, want tenant-a", jobs.gotAuth.CurrentTenantID)
	}
	if jobs.gotInput.SourceID != "source-mysql" || jobs.gotInput.SourceTableID != "table-orders" {
		t.Fatalf("input source = %#v", jobs.gotInput.CreateJobInput)
	}
	if jobs.gotInput.SyncMode != domain.SyncModeIncremental || !jobs.gotInput.Incremental.Enabled {
		t.Fatalf("input sync/incremental = %q/%v", jobs.gotInput.SyncMode, jobs.gotInput.Incremental.Enabled)
	}
	if len(jobs.gotInput.Fields) != 2 || jobs.gotInput.Fields[0] != "id" || jobs.gotInput.Fields[1] != "name" {
		t.Fatalf("input fields = %#v, want [id name]", jobs.gotInput.Fields)
	}
}

func TestCreateJobSQLDraftHandlerRequiresAuth(t *testing.T) {
	jobs := &fakeSQLDraftService{draft: service.SQLDraft{SQL: "SELECT 1;"}}
	engine := newSQLDraftTestEngine(jobs, false)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/sql-draft", strings.NewReader(`{"syncMode":"overwrite"}`))
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body = %s", recorder.Code, recorder.Body.String())
	}
	if jobs.calls != 0 {
		t.Fatalf("BuildSQLDraft calls = %d, want 0", jobs.calls)
	}
}

func TestCreateJobSQLDraftHandlerRejectsInvalidJSON(t *testing.T) {
	jobs := &fakeSQLDraftService{}
	engine := newSQLDraftTestEngine(jobs, true)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/sql-draft", strings.NewReader(`{"sourceId":`))
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", recorder.Code, recorder.Body.String())
	}
	if jobs.calls != 0 {
		t.Fatalf("BuildSQLDraft calls = %d, want 0", jobs.calls)
	}
}

func TestCreateJobSQLDraftHandlerMapsErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"validation", &service.SQLDraftValidationError{Reason: "字段选择非法"}, http.StatusBadRequest},
		{"not found", errors.New("source not found"), http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			jobs := &fakeSQLDraftService{err: tc.err}
			engine := newSQLDraftTestEngine(jobs, true)

			request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/sql-draft", strings.NewReader(`{"syncMode":"overwrite"}`))
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			var response map[string]string
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if response["error"] != tc.err.Error() {
				t.Fatalf("error = %q, want %q", response["error"], tc.err.Error())
			}
		})
	}
}
