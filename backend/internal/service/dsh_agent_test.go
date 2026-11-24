package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestFlinkSQLAgentServiceChat(t *testing.T) {
	var requestBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dsh-token" {
			t.Fatalf("unexpected authorization: %s", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"conversationId": "conv-1",
			"message":        "done",
			"sql":            "SELECT 1",
			"warnings":       []string{"w"},
		})
	}))
	defer server.Close()

	service := NewFlinkSQLAgentService(config.Config{
		DSHAgentURL:            server.URL,
		DSHAgentServiceToken:   "dsh-token",
		DSHAgentTimeoutSeconds: 10,
	})
	result, err := service.Chat(context.Background(), AuthContext{CurrentTenantID: "tenant-1"}, domain.SyncJob{
		ID:   "job-1",
		Name: "demo",
	}, FlinkSQLAgentInput{
		Message:    "add comment",
		CurrentSQL: "SELECT 1",
	})
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if result.SQL != "SELECT 1" || result.ConversationID != "conv-1" {
		t.Fatalf("unexpected result: %#v", result)
	}
	contextPayload, ok := requestBody["context"].(map[string]any)
	if !ok || contextPayload["tenantId"] != "tenant-1" {
		t.Fatalf("unexpected context: %#v", requestBody)
	}
}

func TestFlinkSQLAgentServiceRequiresConfiguration(t *testing.T) {
	service := NewFlinkSQLAgentService(config.Config{})
	if service.Enabled() {
		t.Fatal("Enabled() = true without DSH configuration")
	}
	_, err := service.Chat(context.Background(), AuthContext{}, domain.SyncJob{}, FlinkSQLAgentInput{Message: "x"})
	if err == nil {
		t.Fatal("Chat() succeeded without DSH configuration")
	}
}

func TestFlinkSQLAgentServiceEnabledRequiresURLAndToken(t *testing.T) {
	for name, cfg := range map[string]config.Config{
		"url only":   {DSHAgentURL: "http://dsh"},
		"token only": {DSHAgentServiceToken: "token"},
		"both":       {DSHAgentURL: "http://dsh", DSHAgentServiceToken: "token"},
	} {
		t.Run(name, func(t *testing.T) {
			service := NewFlinkSQLAgentService(cfg)
			want := name == "both"
			if got := service.Enabled(); got != want {
				t.Fatalf("Enabled() = %v, want %v", got, want)
			}
		})
	}
}
