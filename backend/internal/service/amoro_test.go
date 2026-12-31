package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
)

func TestAmoroServiceReadsAMSAndIcebergRESTEndpoints(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if username, password, ok := r.BasicAuth(); !ok || username != "admin" || password != "secret" {
			t.Fatalf("BasicAuth = %q/%q/%v, want admin/secret/true", username, password, ok)
		}
		requests = append(requests, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/catalogs":
			_, _ = w.Write([]byte(`{"code":0,"result":[{"name":"catalog","tableFormatList":["ICEBERG"]}]}`))
		case "/api/ams/v1/catalogs/catalog":
			_, _ = w.Write([]byte(`{"code":0,"result":{"name":"catalog","optimizerGroup":"default","tableFormatList":["ICEBERG"],"properties":{"warehouse":"s3://warehouse"}}}`))
		case "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":0,"result":[{"resourceGroup":{"name":"default","container":"local","properties":{"memory":"1024"}}}]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces":
			_, _ = w.Write([]byte(`{"namespaces":[["analytics"],["ods"]]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces/analytics/tables":
			_, _ = w.Write([]byte(`{"identifiers":[{"namespace":["analytics"],"name":"orders"},"events"]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces/ods/tables":
			_, _ = w.Write([]byte(`{"identifiers":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := NewAmoroService(config.Config{
		AmoroRestURI:   server.URL + "/api/iceberg/rest",
		AmoroWarehouse: "catalog",
		AmoroUsername:  "admin",
		AmoroPassword:  "secret",
	})

	catalogs, err := svc.Catalogs(t.Context())
	if err != nil {
		t.Fatalf("Catalogs() error = %v", err)
	}
	if len(catalogs) != 1 || catalogs[0].Name != "catalog" || catalogs[0].Format != "ICEBERG" {
		t.Fatalf("Catalogs() = %#v", catalogs)
	}

	catalog, err := svc.Catalog(t.Context())
	if err != nil {
		t.Fatalf("Catalog() error = %v", err)
	}
	if catalog.Name != "catalog" || catalog.OptimizerGroup != "default" {
		t.Fatalf("Catalog() = %#v", catalog)
	}

	databases, err := svc.Databases(t.Context(), "catalog")
	if err != nil {
		t.Fatalf("Databases() error = %v", err)
	}
	if got, want := databases, []string{"analytics", "ods"}; !equalStrings(got, want) {
		t.Fatalf("Databases() = %#v, want %#v", got, want)
	}

	tables, err := svc.Tables(t.Context(), "catalog", "analytics")
	if err != nil {
		t.Fatalf("Tables() error = %v", err)
	}
	if len(tables) != 2 || tables[0].Table != "events" || tables[1].Table != "orders" {
		t.Fatalf("Tables() = %#v", tables)
	}

	groups, err := svc.OptimizerGroups(t.Context())
	if err != nil {
		t.Fatalf("OptimizerGroups() error = %v", err)
	}
	if len(groups) != 1 || groups[0].Name != "default" || groups[0].ID != "amoro-group-default" {
		t.Fatalf("OptimizerGroups() = %#v", groups)
	}

	wantRequests := []string{
		"/api/ams/v1/catalogs",
		"/api/ams/v1/catalogs/catalog",
		"/api/iceberg/rest/v1/catalogs/catalog/namespaces",
		"/api/iceberg/rest/v1/catalogs/catalog/namespaces/analytics/tables",
		"/api/ams/v1/optimize/resourceGroups",
	}
	for _, want := range wantRequests {
		if !containsRequest(requests, want) {
			t.Fatalf("requests = %#v, missing %q", requests, want)
		}
	}
}

func TestAmoroServiceOptimizerContainersParsesAMSResultShapes(t *testing.T) {
	cases := []struct {
		name   string
		result string
		want   []string
	}{
		{name: "array", result: `["local","kubernetes"]`, want: []string{"kubernetes", "local"}},
		{name: "containers object", result: `{"containers":["local","kubernetes"]}`, want: []string{"kubernetes", "local"}},
		{name: "items object", result: `{"items":[{"name":"local"},{"container":"kubernetes"}]}`, want: []string{"kubernetes", "local"}},
		{name: "data object", result: `{"data":["local","kubernetes"]}`, want: []string{"kubernetes", "local"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/ams/v1/optimize/containers/get" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"message":"success","code":200,"result":` + tc.result + `}`))
			}))
			defer server.Close()

			svc := NewAmoroService(config.Config{AmoroRestURI: server.URL})
			got, err := svc.OptimizerContainers(t.Context())
			if err != nil {
				t.Fatalf("OptimizerContainers() error = %v", err)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("OptimizerContainers() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestAmoroServiceRequiresConfiguredCatalog(t *testing.T) {
	svc := NewAmoroService(config.Config{AmoroRestURI: "http://127.0.0.1:1"})
	if _, err := svc.Catalog(t.Context()); err == nil {
		t.Fatal("Catalog() error = nil, want missing AMORO_WAREHOUSE error")
	}
}

func equalStrings(left, right []string) bool {
	leftBytes, _ := json.Marshal(left)
	rightBytes, _ := json.Marshal(right)
	return string(leftBytes) == string(rightBytes)
}

func containsRequest(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestAmoroOverviewUsesRealStatusPagingAndMasksSecrets(t *testing.T) {
	var groupPages []string
	pageOne := make([]map[string]any, 0, 100)
	pageOne = append(pageOne, map[string]any{
		"tableIdentifier": map[string]any{"catalog": "catalog", "database": "analytics", "tableName": "orders"},
		"tableName":       "catalog.analytics.orders",
		"optimizeStatus":  "minor_optimizing",
		"fileCount":       7,
		"fileSize":        0,
		"groupName":       "default",
	})
	for i := 0; i < 99; i++ {
		pageOne = append(pageOne, map[string]any{
			"tableIdentifier": map[string]any{"catalog": "catalog", "database": "analytics", "tableName": "ignored"},
			"optimizeStatus":  "idle",
			"fileCount":       0,
			"fileSize":        0,
			"groupName":       "default",
		})
	}
	pageTwo := []map[string]any{{
		"tableIdentifier": map[string]any{"catalog": "catalog", "database": "analytics", "tableName": "events"},
		"tableName":       "catalog.analytics.events",
		"optimizeStatus":  "idle",
		"fileCount":       0,
		"fileSize":        123,
		"groupName":       "default",
	}}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/catalogs/catalog":
			_, _ = w.Write([]byte(`{"code":200,"result":{"name":"catalog","optimizerGroup":"default","properties":{"warehouse":"s3://warehouse","jdbc.password":"catalog-secret","s3.secret-access-key":"catalog-ak","s3.endpoint":"http://minio:9000"}}}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces":
			_, _ = w.Write([]byte(`{"namespaces":[["analytics"]]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces/analytics/tables":
			_, _ = w.Write([]byte(`{"identifiers":["orders","events"]}`))
		case "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":200,"result":[` +
				`{"resourceGroup":{"name":"default","container":"local","properties":{"memory":"1024","accessKey":"ak-secret","secretKey":"group-secret","custom":"x"}},"occupationCore":0,"occupationMemory":0},` +
				`{"resourceGroup":{"name":"empty","container":"local","properties":{}},"occupationCore":0,"occupationMemory":0}]}`))
		case "/api/ams/v1/optimize/optimizerGroups/default/tables":
			groupPages = append(groupPages, r.URL.Query().Get("page"))
			if r.URL.Query().Get("page") == "2" {
				_, _ = w.Write([]byte(`{"code":200,"result":{"list":` + amoroTestJSON(t, pageTwo) + `,"total":101}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":` + amoroTestJSON(t, pageOne) + `,"total":101}}`))
		case "/api/ams/v1/optimize/optimizerGroups/empty/tables":
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[],"total":0}}`))
		case "/api/ams/v1/optimize/optimizerGroups/default/optimizers":
			if r.URL.Query().Get("pageSize") != "1" {
				t.Errorf("overview optimizer probe pageSize = %q, want 1", r.URL.Query().Get("pageSize"))
			}
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[{"groupName":"default"}],"total":1}}`))
		case "/api/ams/v1/optimize/optimizerGroups/empty/optimizers":
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[],"total":0}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := NewAmoroService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog",
		AmoroUsername:  "admin",
		AmoroPassword:  "secret",
	})
	overview, err := svc.Overview(t.Context())
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}
	if overview.Catalog.Name != "catalog" {
		t.Fatalf("Overview().Catalog = %#v", overview.Catalog)
	}
	if overview.Catalog.Properties["jdbc.password"] != "******" || overview.Catalog.Properties["s3.secret-access-key"] != "******" {
		t.Fatalf("catalog properties were not masked: %#v", overview.Catalog.Properties)
	}
	if overview.Catalog.Properties["warehouse"] != "s3://warehouse" || overview.Catalog.Properties["s3.endpoint"] != "http://minio:9000" {
		t.Fatalf("catalog non-sensitive properties changed: %#v", overview.Catalog.Properties)
	}
	if len(overview.Warnings) != 0 {
		t.Fatalf("Overview().Warnings = %#v, want none", overview.Warnings)
	}
	if len(overview.Tables) != 2 {
		t.Fatalf("Overview().Tables = %#v", overview.Tables)
	}
	tables := map[string]AmoroTableInfo{}
	for _, table := range overview.Tables {
		tables[table.Table] = table
	}
	orders := tables["orders"]
	if orders.Status != "minor" || orders.OptimizerGroup != "default" ||
		orders.PendingFileCount == nil || *orders.PendingFileCount != 7 ||
		orders.PendingFileSize == nil || *orders.PendingFileSize != 0 || orders.UpdatedAt != "" {
		t.Fatalf("orders = %#v", orders)
	}
	events := tables["events"]
	if events.Status != "idle" || events.OptimizerGroup != "default" ||
		events.PendingFileCount == nil || *events.PendingFileCount != 0 ||
		events.PendingFileSize == nil || *events.PendingFileSize != 123 {
		t.Fatalf("events = %#v", events)
	}
	if len(groupPages) != 2 || groupPages[0] != "1" || groupPages[1] != "2" {
		t.Fatalf("group table pages = %#v, want [1 2]", groupPages)
	}
	groups := map[string]AmoroGroupInfo{}
	for _, group := range overview.Groups {
		groups[group.Name] = group
	}
	defaultGroup := groups["default"]
	if defaultGroup.Status != "unknown" || defaultGroup.OptimizerCount == nil || *defaultGroup.OptimizerCount != 1 || defaultGroup.TableCount != 101 {
		t.Fatalf("default group = %#v", defaultGroup)
	}
	if defaultGroup.Properties["accessKey"] != "******" || defaultGroup.Properties["secretKey"] != "******" || defaultGroup.Properties["custom"] != "x" {
		t.Fatalf("group properties were not masked: %#v", defaultGroup.Properties)
	}
	emptyGroup := groups["empty"]
	if emptyGroup.Status != "inactive" || emptyGroup.OptimizerCount == nil || *emptyGroup.OptimizerCount != 0 {
		t.Fatalf("empty group = %#v", emptyGroup)
	}

	payload, err := json.Marshal(overview)
	if err != nil {
		t.Fatalf("marshal overview: %v", err)
	}
	text := string(payload)
	for _, secret := range []string{"catalog-secret", "catalog-ak", "ak-secret", "group-secret"} {
		if strings.Contains(text, secret) {
			t.Fatalf("overview leaked secret %q: %s", secret, text)
		}
	}
	if !strings.Contains(text, `"optimizerCount":0`) {
		t.Fatalf("overview omitted zero optimizerCount: %s", text)
	}
	if !strings.Contains(text, `"pendingFileCount":0`) {
		t.Fatalf("overview replaced zero pendingFileCount: %s", text)
	}
}

func TestAmoroServiceOptimizersParsesRealFieldsAndHidesToken(t *testing.T) {
	var gotGroup string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if username, password, ok := r.BasicAuth(); !ok || username != "admin" || password != "secret" {
			t.Fatalf("BasicAuth = %q/%q/%v", username, password, ok)
		}
		gotGroup = r.URL.Path
		if r.URL.Query().Get("page") != "2" || r.URL.Query().Get("pageSize") != "2" {
			t.Fatalf("query = %q", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success","result":{"list":[` +
			`{"startTime":1700000000000,"touchTime":1700000060000,"jobId":"job-123","groupName":"default","coreNumber":2,"memory":910,"jobStatus":"RUNNING","container":"local","token":"optimizer-secret-token"}` +
			`],"total":3}}`))
	}))
	defer server.Close()

	svc := NewAmoroService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog",
		AmoroUsername:  "admin",
		AmoroPassword:  "secret",
	})
	page, err := svc.Optimizers(t.Context(), "default", 2, 2)
	if err != nil {
		t.Fatalf("Optimizers() error = %v", err)
	}
	if gotGroup != "/api/ams/v1/optimize/optimizerGroups/default/optimizers" {
		t.Fatalf("path = %q", gotGroup)
	}
	if page.Total != 3 || len(page.Items) != 1 {
		t.Fatalf("page = %#v", page)
	}
	optimizer := page.Items[0]
	if optimizer.Group != "default" || optimizer.Container != "local" ||
		optimizer.Parallelism == nil || *optimizer.Parallelism != 2 ||
		optimizer.MemoryMb == nil || *optimizer.MemoryMb != 910 ||
		optimizer.ResourceID != "job-123" ||
		optimizer.StartTime != "2023-11-14T22:13:20Z" ||
		optimizer.TouchTime != "2023-11-14T22:14:20Z" {
		t.Fatalf("optimizer = %#v", optimizer)
	}
	payload, _ := json.Marshal(page)
	if strings.Contains(string(payload), "optimizer-secret-token") || strings.Contains(string(payload), "token") {
		t.Fatalf("optimizer page leaked token: %s", payload)
	}
}

func TestAmoroServiceOptimizersAllGroupEmptyAndValidation(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"result":{"list":[],"total":0}}`))
	}))
	defer server.Close()
	svc := NewAmoroService(config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"})
	page, err := svc.Optimizers(t.Context(), "", 1, 20)
	if err != nil {
		t.Fatalf("Optimizers() error = %v", err)
	}
	if path != "/api/ams/v1/optimize/optimizerGroups/all/optimizers" {
		t.Fatalf("path = %q", path)
	}
	if page.Total != 0 || page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("empty page = %#v", page)
	}
	for _, tc := range []struct {
		group    string
		page     int
		pageSize int
	}{
		{group: "default", page: 0, pageSize: 20},
		{group: "default", page: 1, pageSize: 0},
		{group: "default", page: 1, pageSize: 501},
		{group: "bad group", page: 1, pageSize: 20},
	} {
		if _, err := svc.Optimizers(t.Context(), tc.group, tc.page, tc.pageSize); err == nil {
			t.Fatalf("Optimizers(%q, %d, %d) error = nil", tc.group, tc.page, tc.pageSize)
		}
	}
}

func TestAmoroServiceCreateOptimizerPostsSubmittedRequest(t *testing.T) {
	var calls int
	var payload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/api/ams/v1/optimize/optimizers" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if username, password, ok := r.BasicAuth(); !ok || username != "admin" || password != "secret" {
			t.Fatalf("BasicAuth = %q/%q/%v", username, password, ok)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"result":"success to create optimizer"}`))
	}))
	defer server.Close()
	svc := NewAmoroService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog",
		AmoroUsername:  "admin",
		AmoroPassword:  "secret",
	})
	if err := svc.CreateOptimizer(t.Context(), "default", 4); err != nil {
		t.Fatalf("CreateOptimizer() error = %v", err)
	}
	if payload["optimizerGroup"] != "default" || payload["parallelism"] != float64(4) {
		t.Fatalf("payload = %#v", payload)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	for _, tc := range []struct {
		group       string
		parallelism int
	}{
		{group: "", parallelism: 4},
		{group: "all", parallelism: 4},
		{group: "bad group", parallelism: 4},
		{group: "default", parallelism: 0},
		{group: "default", parallelism: -1},
		{group: "default", parallelism: 10001},
	} {
		if err := svc.CreateOptimizer(t.Context(), tc.group, tc.parallelism); err == nil {
			t.Fatalf("CreateOptimizer(%q, %d) error = nil", tc.group, tc.parallelism)
		}
	}
	if calls != 1 {
		t.Fatalf("invalid CreateOptimizer requests reached AMS: calls = %d", calls)
	}
}

func TestAmoroServiceOptimizingProcessesAndTasksUseTableHistoryPaths(t *testing.T) {
	var taskPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if username, password, ok := r.BasicAuth(); !ok || username != "admin" || password != "secret" {
			t.Fatalf("BasicAuth = %q/%q/%v", username, password, ok)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/tables/catalogs/catalog/dbs/analytics/tables/orders/optimizing-processes":
			if r.URL.Query().Get("page") != "1" || r.URL.Query().Get("pageSize") != "20" {
				t.Fatalf("process query = %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[` +
				`{"tableId":1,"catalogName":"catalog","dbName":"analytics","tableName":"orders","processId":"p-1","startTime":1700000000000,"optimizingType":"MINOR","status":"SUCCESS","failReason":null,"duration":1132,"finishTime":1700000001132,"inputFiles":{"fileCnt":5,"totalSize":17195},"outputFiles":{"fileCnt":1,"totalSize":5515},"summary":{"secret":"do-not-leak"}}` +
				`],"total":1}}`))
		case "/api/ams/v1/tables/catalogs/catalog/dbs/analytics/tables/empty/optimizing-processes":
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[],"total":0}}`))
		case "/api/ams/v1/tables/catalogs/catalog/dbs/analytics/tables/orders/optimizing-processes/p-1/tasks":
			taskPath = r.URL.Path
			if r.URL.Query().Get("page") != "2" || r.URL.Query().Get("pageSize") != "5" {
				t.Fatalf("task query = %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[` +
				`{"taskId":9007199254740993,"processId":"p-1","status":"SUCCESS","startTime":1700000000000,"endTime":1700000001000,"costTime":1000,"failReason":null,"inputFiles":{"fileCnt":2,"totalSize":100},"outputFiles":{"fileCnt":1,"totalSize":40},"optimizerToken":"secret-optimizer-token","summary":{"optimizer.token":"secret-optimizer-token","retry-count":"0"}}` +
				`],"total":1}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	svc := NewAmoroService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog",
		AmoroUsername:  "admin",
		AmoroPassword:  "secret",
	})

	processes, err := svc.OptimizingProcesses(t.Context(), "catalog", "analytics", "orders", 1, 20)
	if err != nil {
		t.Fatalf("OptimizingProcesses() error = %v", err)
	}
	if processes.Total != 1 || len(processes.Items) != 1 {
		t.Fatalf("processes = %#v", processes)
	}
	process := processes.Items[0]
	if process.ProcessID != "p-1" || process.OptimizingType != "MINOR" || process.Status != "SUCCESS" ||
		process.StartTime != "2023-11-14T22:13:20Z" ||
		process.EndTime != "2023-11-14T22:13:21.132Z" ||
		process.DurationMs == nil || *process.DurationMs != 1132 ||
		process.InputFileCount == nil || *process.InputFileCount != 5 ||
		process.InputSize == nil || *process.InputSize != 17195 ||
		process.OutputFileCount == nil || *process.OutputFileCount != 1 ||
		process.OutputSize == nil || *process.OutputSize != 5515 ||
		process.FailReason != "" {
		t.Fatalf("process = %#v", process)
	}
	processJSON, _ := json.Marshal(processes)
	if strings.Contains(string(processJSON), "do-not-leak") || strings.Contains(string(processJSON), "summary") {
		t.Fatalf("process response leaked summary: %s", processJSON)
	}

	empty, err := svc.OptimizingProcesses(t.Context(), "catalog", "analytics", "empty", 1, 20)
	if err != nil {
		t.Fatalf("OptimizingProcesses(empty) error = %v", err)
	}
	emptyJSON, _ := json.Marshal(empty)
	if empty.Total != 0 || empty.Items == nil || !strings.Contains(string(emptyJSON), `"items":[]`) {
		t.Fatalf("empty processes = %s", emptyJSON)
	}

	tasks, err := svc.OptimizingTasks(t.Context(), "catalog", "analytics", "orders", "p-1", 2, 5)
	if err != nil {
		t.Fatalf("OptimizingTasks() error = %v", err)
	}
	if taskPath != "/api/ams/v1/tables/catalogs/catalog/dbs/analytics/tables/orders/optimizing-processes/p-1/tasks" {
		t.Fatalf("task path = %q", taskPath)
	}
	if tasks.Total != 1 || len(tasks.Items) != 1 {
		t.Fatalf("tasks = %#v", tasks)
	}
	task := tasks.Items[0]
	if task.TaskID != "9007199254740993" || task.Status != "SUCCESS" ||
		task.StartTime != "2023-11-14T22:13:20Z" ||
		task.EndTime != "2023-11-14T22:13:21Z" ||
		task.DurationMs == nil || *task.DurationMs != 1000 ||
		task.InputFileCount == nil || *task.InputFileCount != 2 ||
		task.InputSize == nil || *task.InputSize != 100 ||
		task.OutputFileCount == nil || *task.OutputFileCount != 1 ||
		task.OutputSize == nil || *task.OutputSize != 40 {
		t.Fatalf("task = %#v", task)
	}
	taskJSON, _ := json.Marshal(tasks)
	if strings.Contains(string(taskJSON), "secret-optimizer-token") || strings.Contains(string(taskJSON), "optimizerToken") || strings.Contains(string(taskJSON), "summary") {
		t.Fatalf("task response leaked sensitive fields: %s", taskJSON)
	}

	if _, err := svc.OptimizingProcesses(t.Context(), "other", "analytics", "orders", 1, 20); err == nil || !strings.Contains(err.Error(), "不在当前配置范围") {
		t.Fatalf("unconfigured catalog error = %v", err)
	}
	if _, err := svc.OptimizingProcesses(t.Context(), "catalog", "../bad", "orders", 1, 20); err == nil {
		t.Fatal("invalid database path segment accepted")
	}
	if _, err := svc.OptimizingTasks(t.Context(), "catalog", "analytics", "orders", "", 1, 20); err == nil {
		t.Fatal("empty processId accepted")
	}
	if _, err := svc.OptimizingProcesses(t.Context(), "catalog", "analytics", "orders", 1, 501); err == nil {
		t.Fatal("invalid pageSize accepted")
	}
}

func TestAmoroServiceUpdateOptimizerGroupPreservesExistingProperties(t *testing.T) {
	var putPayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":200,"result":[{"resourceGroup":{"name":"default","container":"local","properties":{"memory":"1024","secret-key":"old-secret","jdbc.password":"old-pass","custom":"keep"}}}]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/ams/v1/optimize/resourceGroups":
			if err := json.NewDecoder(r.Body).Decode(&putPayload); err != nil {
				t.Fatalf("decode update body: %v", err)
			}
			_, _ = w.Write([]byte(`{"code":200,"result":"updated"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	svc := NewAmoroService(config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"})
	err := svc.UpdateOptimizerGroup(t.Context(), AmoroGroupMutation{
		Name:      "default",
		Container: "local",
		Properties: map[string]string{
			"memory":     " 2048 ",
			"secret-key": "******",
			"newProp":    "new",
		},
	})
	if err != nil {
		t.Fatalf("UpdateOptimizerGroup() error = %v", err)
	}
	properties, _ := putPayload["properties"].(map[string]any)
	want := map[string]string{
		"memory":        "2048",
		"secret-key":    "old-secret",
		"jdbc.password": "old-pass",
		"custom":        "keep",
		"newProp":       "new",
	}
	if len(properties) != len(want) {
		t.Fatalf("updated properties = %#v, want %#v", properties, want)
	}
	for key, value := range want {
		if properties[key] != value {
			t.Fatalf("updated property %s = %#v, want %#v", key, properties[key], value)
		}
	}
	if putPayload["name"] != "default" || putPayload["container"] != "local" {
		t.Fatalf("updated group payload = %#v", putPayload)
	}

	groups, err := svc.OptimizerGroups(t.Context())
	if err != nil {
		t.Fatalf("OptimizerGroups() error = %v", err)
	}
	if len(groups) != 1 || groups[0].Properties["secret-key"] != "******" || groups[0].Properties["jdbc.password"] != "******" {
		t.Fatalf("OptimizerGroups() leaked sensitive properties: %#v", groups)
	}
}

func amoroTestJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal test fixture: %v", err)
	}
	return string(encoded)
}
