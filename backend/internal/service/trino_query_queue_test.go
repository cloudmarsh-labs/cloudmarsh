package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
)

func TestTrinoQueryQueueCompleteFlow(t *testing.T) {
	keyPath := writeTestPrivateKey(t, newTestRSAKey(t))
	requestStarted := make(chan struct{}, 10)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestStarted <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"trino-query","columns":[{"name":"status","type":"varchar"}],"data":[["complete"]],"stats":{"state":"FINISHED"}}`))
	}))
	defer server.Close()
	authService := newTestAuthService(t, keyPath)
	runner := NewTrinoQueryService(testTrinoConfig(server.URL, keyPath), authService)
	queue := NewTrinoQueryQueue(testTrinoConfig(server.URL, keyPath), runner)
	queue.Start()
	defer queue.Stop()
	owner := AuthContext{User: AuthUser{ID: "owner", Username: "owner"}, CurrentTenantID: "tenant"}

	if _, err := queue.Submit(owner, TrinoQuerySubmitInput{SQL: "DELETE FROM lakehouse.ods.orders", GroupID: "adhoc"}); err == nil {
		t.Fatal("write SQL was accepted in read-only mode")
	}
	first, err := queue.Submit(owner, TrinoQuerySubmitInput{SQL: "SELECT 1", GroupID: "adhoc"})
	if err != nil {
		t.Fatalf("Submit(first) error = %v", err)
	}
	select {
	case <-requestStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("query did not reach Trino")
	}
	second, err := queue.Submit(owner, TrinoQuerySubmitInput{SQL: "SELECT 2", GroupID: "adhoc"})
	if err != nil {
		t.Fatalf("Submit(second) error = %v", err)
	}
	waiting := queue.OverviewFor(owner)
	if len(waiting.Active) != 2 || waiting.Resources.Groups[0].Waiting != 1 {
		t.Fatalf("waiting queue = %#v", waiting.Active)
	}
	if _, err := queue.Cancel(second.ID, owner); err != nil {
		t.Fatalf("Cancel(waiting) error = %v", err)
	}
	close(release)
	if _, err := waitTrinoQueueEntries(queue, owner, 2); err != nil {
		t.Fatalf("wait for first query: %v", err)
	}
	result, err := queue.Result(first.ID, owner)
	if err != nil || len(result.Rows) != 1 || result.Rows[0][0] != "complete" {
		t.Fatalf("Result(first) = %#v, error = %v", result, err)
	}
	if _, err := queue.Result(second.ID, owner); err == nil {
		t.Fatal("cancelled query returned a result")
	}
}

func TestTrinoQueryQueueStartBeforeSubmitAndResubmitAfterIdle(t *testing.T) {
	keyPath := writeTestPrivateKey(t, newTestRSAKey(t))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"trino-query","columns":[{"name":"status","type":"varchar"}],"data":[["complete"]],"stats":{"state":"FINISHED"}}`))
	}))
	defer server.Close()
	cfg := testTrinoConfig(server.URL, keyPath)
	queue := NewTrinoQueryQueue(cfg, NewTrinoQueryService(cfg, newTestAuthService(t, keyPath)))
	owner := AuthContext{User: AuthUser{ID: "owner", Username: "owner"}, CurrentTenantID: "tenant"}
	queue.Start()
	defer queue.Stop()

	// Give the started workers time to idle-wait before the first submission.
	time.Sleep(50 * time.Millisecond)

	first, err := queue.Submit(owner, TrinoQuerySubmitInput{SQL: "SELECT 1", GroupID: "adhoc"})
	if err != nil {
		t.Fatalf("Submit(first) error = %v", err)
	}
	if _, err := waitTrinoQueueEntries(queue, owner, 1); err != nil {
		t.Fatalf("wait for first query: %v", err)
	}
	if _, err := queue.Result(first.ID, owner); err != nil {
		t.Fatalf("Result(first) error = %v", err)
	}

	// Let the worker return to idle after the first completion and submit again.
	time.Sleep(50 * time.Millisecond)

	second, err := queue.Submit(owner, TrinoQuerySubmitInput{SQL: "SELECT 2", GroupID: "adhoc"})
	if err != nil {
		t.Fatalf("Submit(second) error = %v", err)
	}
	if _, err := waitTrinoQueueEntries(queue, owner, 2); err != nil {
		t.Fatalf("wait for second query: %v", err)
	}
	result, err := queue.Result(second.ID, owner)
	if err != nil || len(result.Rows) != 1 || result.Rows[0][0] != "complete" {
		t.Fatalf("Result(second) = %#v, error = %v", result, err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("Trino request count = %d, want 2", got)
	}
}

func TestTrinoQueryQueueStopWakesIdleWorkers(t *testing.T) {
	keyPath := writeTestPrivateKey(t, newTestRSAKey(t))
	cfg := testTrinoConfig("http://127.0.0.1:1", keyPath)
	queue := NewTrinoQueryQueue(cfg, NewTrinoQueryService(cfg, newTestAuthService(t, keyPath)))
	queue.Start()
	time.Sleep(50 * time.Millisecond)

	done := make(chan struct{})
	go func() {
		queue.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not unblock idle workers")
	}
}

func TestTrinoQueryQueueResourceAndOwnership(t *testing.T) {
	keyPath := writeTestPrivateKey(t, newTestRSAKey(t))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"finished","data":[[1]],"stats":{"state":"FINISHED"}}`))
	}))
	defer server.Close()
	queue := NewTrinoQueryQueue(testTrinoConfig(server.URL, keyPath), NewTrinoQueryService(testTrinoConfig(server.URL, keyPath), newTestAuthService(t, keyPath)))
	owner := AuthContext{User: AuthUser{ID: "owner", Username: "owner", DisplayName: "负责人"}, CurrentTenantID: "tenant"}
	ownerOtherUser := owner
	ownerOtherUser.User.ID = "owner-other"
	foreign := owner
	foreign.User.ID = "foreign"
	foreign.CurrentTenantID = "foreign-tenant"
	first, err := queue.Submit(owner, TrinoQuerySubmitInput{SQL: "SELECT 1", GroupID: "batch", Priority: "normal"})
	if err != nil {
		t.Fatalf("Submit(first) error = %v", err)
	}
	second, err := queue.Submit(owner, TrinoQuerySubmitInput{SQL: "SELECT 2", GroupID: "batch", Priority: "interactive"})
	if err != nil {
		t.Fatalf("Submit(second) error = %v", err)
	}
	for _, entry := range []TrinoQueryQueueEntry{first, second} {
		if _, err := queue.Cancel(entry.ID, owner); err != nil {
			t.Fatalf("Cancel(%s) error = %v", entry.ID, err)
		}
	}
	for _, entry := range []TrinoQueryQueueEntry{first, second} {
		if _, err := queue.Submit(owner, TrinoQuerySubmitInput{SQL: entry.SQLPreview, GroupID: "batch", Priority: entry.Priority}); err != nil {
			t.Fatalf("Submit(%s) error = %v", entry.SQLPreview, err)
		}
	}
	overview := queue.OverviewFor(owner)
	queued := map[string]TrinoQueryQueueEntry{}
	for _, entry := range overview.Active {
		if entry.Status == "queued" {
			queued[entry.SQLPreview] = entry
		}
	}
	if queued["SELECT 2"].Position >= queued["SELECT 1"].Position {
		t.Fatalf("interactive query must precede normal query: %#v", queued)
	}
	ownerView := queue.OverviewFor(ownerOtherUser)
	if len(ownerView.Active) != 2 {
		t.Fatalf("same tenant queue = %#v", ownerView.Active)
	}
	for _, entry := range ownerView.Active {
		if entry.Submitter != "同租户用户" {
			t.Fatalf("same tenant submitter = %q, want redacted", entry.Submitter)
		}
	}
	if len(queue.OverviewFor(foreign).Active) != 0 {
		t.Fatal("foreign tenant saw queue rows")
	}
	if _, err := queue.Cancel(first.ID, ownerOtherUser); err != ErrTrinoQueryQueueForbidden {
		t.Fatalf("Cancel by other user error = %v, want forbidden", err)
	}
	if _, err := queue.Cancel(first.ID, owner); err != nil {
		t.Fatalf("Cancel by owner error = %v", err)
	}
	if _, err := queue.Result(second.ID, owner); err != ErrTrinoQueryQueueFailed && err == nil {
		t.Fatal("unfinished query returned a result")
	}
}

func TestTrinoQueryQueueConfiguration(t *testing.T) {
	t.Setenv("TRINO_QUERY_RESOURCE_GROUPS_JSON", `[{"id":"qa","name":"测试组","concurrency":4}]`)
	cfg := config.Load()
	if len(cfg.TrinoQueryResourceGroups) != 1 || cfg.TrinoQueryResourceGroups[0].ID != "qa" || cfg.TrinoQueryQueueDefaultGroup != "qa" {
		raw, _ := json.Marshal(cfg.TrinoQueryResourceGroups)
		t.Fatalf("configured groups = %s default = %q", raw, cfg.TrinoQueryQueueDefaultGroup)
	}
	t.Setenv("TRINO_QUERY_RESOURCE_GROUPS_JSON", `[{"id":"broken","name":"错误配置","concurrency":0}]`)
	broken := config.Load()
	if broken.TrinoQueryResourceGroups[0].ID == "broken" || len(broken.TrinoQueryResourceGroups) == 0 {
		t.Fatalf("invalid resource configuration was not replaced by the built-in groups: %#v", broken.TrinoQueryResourceGroups)
	}
}

func newTestAuthService(t *testing.T, keyPath string) *AuthService {
	t.Helper()
	return NewAuthService(nil, testTrinoConfig("", keyPath))
}

func testTrinoConfig(baseURL, keyPath string) config.Config {
	cfg := config.Config{
		TrinoBaseURL:                 baseURL,
		TrinoCatalog:                 "lakehouse",
		TrinoQueryTimeoutSeconds:     5,
		TrinoQueryMaxRows:            10,
		TrinoQueryReadOnly:           true,
		TrinoQueryResourceGroupsJSON: `[{"id":"adhoc","name":"即席分析","concurrency":1},{"id":"batch","name":"批量计算","concurrency":1}]`,
		TrinoJWTIssuer:               "lakehouse-platform",
		TrinoJWTAudience:             "trino",
		TrinoJWTPrivateKeyFile:       keyPath,
		TrinoJWTTTLSeconds:           900,
		TrinoJWTKeyID:                "test",
		TrinoSuperAdminPrincipal:     "admin",
	}
	cfg.NormalizeTrinoQueryQueue()
	return cfg
}

func waitTrinoQueueEntries(queue *TrinoQueryQueue, owner AuthContext, count int) (TrinoQueryQueueOverview, error) {
	deadline := time.Now().Add(3 * time.Second)
	for {
		overview := queue.OverviewFor(owner)
		if len(overview.Recent) >= count {
			return overview, nil
		}
		if time.Now().After(deadline) {
			return overview, context.DeadlineExceeded
		}
		time.Sleep(10 * time.Millisecond)
	}
}
