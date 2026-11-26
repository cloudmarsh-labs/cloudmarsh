package api

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/service"
)

func TestTrinoQueryQueueRoutesEnforceOwner(t *testing.T) {
	keyPath := writeAPITrinoTestKey(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"api-query","columns":[{"name":"value","type":"integer"}],"data":[[42]],"stats":{"state":"FINISHED"}}`))
	}))
	defer server.Close()
	cfg := config.Config{
		TrinoBaseURL: server.URL, TrinoCatalog: "lakehouse",
		TrinoQueryTimeoutSeconds: 5, TrinoQueryMaxRows: 10, TrinoQueryReadOnly: true,
		TrinoQueryResourceGroupsJSON: `[{"id":"adhoc","name":"即席分析","concurrency":1}]`,
		TrinoJWTIssuer:               "lakehouse-platform", TrinoJWTAudience: "trino",
		TrinoJWTPrivateKeyFile: keyPath, TrinoJWTTTLSeconds: 900, TrinoJWTKeyID: "test", TrinoSuperAdminPrincipal: "admin",
	}
	cfg.NormalizeTrinoQueryQueue()
	auth := service.NewAuthService(nil, cfg)
	queue := service.NewTrinoQueryQueue(cfg, service.NewTrinoQueryService(cfg, auth))
	queue.Start()
	defer queue.Stop()
	owner := service.AuthContext{User: service.AuthUser{ID: "owner", Username: "owner"}, CurrentTenantID: "tenant"}
	other := service.AuthContext{User: service.AuthUser{ID: "other", Username: "other"}, CurrentTenantID: "tenant"}
	router := trinoQueueTestRouter(t, owner, queue)
	submit := gin.New()
	submit.Use(func(c *gin.Context) { c.Set(currentAuthContextKey, owner) })
	submit.POST("/api/v1/trino/query-queue", router.submitTrinoQueryQueue)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/trino/query-queue", strings.NewReader(`{"sql":"SELECT 42","groupId":"adhoc","priority":"normal"}`))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	submit.ServeHTTP(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("submit status = %d: %s", response.Code, response.Body.String())
	}
	var entry service.TrinoQueryQueueEntry
	if err := json.Unmarshal(response.Body.Bytes(), &entry); err != nil {
		t.Fatalf("decode entry: %v", err)
	}
	otherRouter := trinoQueueTestRouter(t, other, queue)
	forbidden := gin.New()
	forbidden.Use(func(c *gin.Context) { c.Set(currentAuthContextKey, other) })
	forbidden.GET("/api/v1/trino/query-queue/:id/result", otherRouter.getTrinoQueryQueueResult)
	notAllowed := httptest.NewRecorder()
	forbidden.ServeHTTP(notAllowed, httptest.NewRequest(http.MethodGet, "/api/v1/trino/query-queue/"+entry.ID+"/result", nil))
	if notAllowed.Code != http.StatusForbidden {
		t.Fatalf("other user result status = %d: %s", notAllowed.Code, notAllowed.Body.String())
	}
}

func trinoQueueTestRouter(t *testing.T, authContext service.AuthContext, queue *service.TrinoQueryQueue) *Handler {
	t.Helper()
	return &Handler{trinoQueryQueue: queue}
}

func writeAPITrinoTestKey(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/key.pem"
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
