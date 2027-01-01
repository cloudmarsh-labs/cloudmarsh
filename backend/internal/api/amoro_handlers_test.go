package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/service"
)

func TestAmoroReadOnlyRoutes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/catalogs":
			_, _ = w.Write([]byte(`{"code":0,"result":[{"name":"catalog"}]}`))
		case "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":0,"result":[{"name":"default"}]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces":
			_, _ = w.Write([]byte(`{"namespaces":[["analytics"]]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces/analytics/tables":
			_, _ = w.Write([]byte(`{"identifiers":["orders"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &Handler{amoro: service.NewAmoroService(config.Config{
		AmoroRestURI:   server.URL,
		AmoroWarehouse: "catalog",
	})}
	router.GET("/api/v1/amoro/catalogs", h.amoroCatalogs)
	router.GET("/api/v1/amoro/catalogs/:catalog/databases", h.amoroDatabases)
	router.GET("/api/v1/amoro/catalogs/:catalog/databases/:db/tables", h.amoroTables)
	router.GET("/api/v1/amoro/optimizer-groups", h.amoroOptimizerGroups)

	cases := []struct {
		path string
		want int
	}{
		{path: "/api/v1/amoro/catalogs", want: http.StatusOK},
		{path: "/api/v1/amoro/catalogs/catalog/databases", want: http.StatusOK},
		{path: "/api/v1/amoro/catalogs/catalog/databases/analytics/tables", want: http.StatusOK},
		{path: "/api/v1/amoro/optimizer-groups", want: http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.path, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, tc.want, response.Body.String())
			}
		})
	}
}

func TestAmoroReadOnlyRoutesReturn501WithoutService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &Handler{}
	router.GET("/api/v1/amoro/catalogs", h.amoroCatalogs)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/amoro/catalogs", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusNotImplemented, response.Body.String())
	}
}

func TestAmoroOverviewHandlerReturnsRealFieldsAndZeroCounts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/catalogs/catalog":
			_, _ = w.Write([]byte(`{"code":200,"result":{"name":"catalog","optimizerGroup":"default","properties":{"warehouse":"s3://warehouse","jdbc.password":"handler-secret"}}}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces":
			_, _ = w.Write([]byte(`{"namespaces":[["analytics"]]}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces/analytics/tables":
			_, _ = w.Write([]byte(`{"identifiers":["orders"]}`))
		case "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":200,"result":[{"resourceGroup":{"name":"default","container":"local","properties":{"memory":"1024"}}}]}`))
		case "/api/ams/v1/optimize/optimizerGroups/default/tables":
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[{"tableIdentifier":{"catalog":"catalog","database":"analytics","tableName":"orders"},"tableName":"catalog.analytics.orders","optimizeStatus":"idle","fileCount":0,"fileSize":0,"groupName":"default"}],"total":1}}`))
		case "/api/ams/v1/optimize/optimizerGroups/default/optimizers":
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[],"total":0}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &Handler{amoro: service.NewAmoroService(config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"})}
	router.GET("/api/v1/amoro/overview", h.amoroOverview)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/amoro/overview", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var body struct {
		Catalog struct {
			Name       string         `json:"name"`
			Properties map[string]any `json:"properties"`
		} `json:"catalog"`
		Groups []map[string]any `json:"groups"`
		Tables []map[string]any `json:"tables"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if body.Catalog.Name != "catalog" || body.Catalog.Properties["jdbc.password"] != "******" {
		t.Fatalf("catalog = %#v", body.Catalog)
	}
	if len(body.Groups) != 1 || body.Groups[0]["name"] != "default" || body.Groups[0]["status"] != "inactive" {
		t.Fatalf("groups = %#v", body.Groups)
	}
	if count, ok := body.Groups[0]["optimizerCount"].(float64); !ok || count != 0 {
		t.Fatalf("optimizerCount = %#v, want explicit 0", body.Groups[0]["optimizerCount"])
	}
	if len(body.Tables) != 1 || body.Tables[0]["status"] != "idle" || body.Tables[0]["optimizerGroup"] != "default" {
		t.Fatalf("tables = %#v", body.Tables)
	}
	if count, ok := body.Tables[0]["pendingFileCount"].(float64); !ok || count != 0 {
		t.Fatalf("pendingFileCount = %#v, want explicit 0", body.Tables[0]["pendingFileCount"])
	}
	if strings.Contains(response.Body.String(), "handler-secret") {
		t.Fatalf("overview leaked catalog password: %s", response.Body.String())
	}
}

func TestAmoroOverviewHandlerReturnsWarningsWhenGroupCallsFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/catalogs/catalog":
			_, _ = w.Write([]byte(`{"code":200,"result":{"name":"catalog"}}`))
		case "/api/iceberg/rest/v1/catalogs/catalog/namespaces":
			_, _ = w.Write([]byte(`{"namespaces":[]}`))
		case "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":200,"result":[{"resourceGroup":{"name":"default","container":"local","properties":{}}}]}`))
		default:
			http.Error(w, "upstream failure details", http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &Handler{amoro: service.NewAmoroService(config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"})}
	router.GET("/api/v1/amoro/overview", h.amoroOverview)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/amoro/overview", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var body struct {
		Groups   []map[string]any `json:"groups"`
		Tables   []any            `json:"tables"`
		Warnings []string         `json:"warnings"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if len(body.Tables) != 0 || len(body.Groups) != 1 || body.Groups[0]["status"] != "unknown" {
		t.Fatalf("overview body = %s", response.Body.String())
	}
	if len(body.Warnings) != 2 {
		t.Fatalf("warnings = %#v, want table and optimizer warnings", body.Warnings)
	}
	if strings.Contains(response.Body.String(), "upstream failure details") {
		t.Fatalf("overview leaked upstream error body: %s", response.Body.String())
	}
}

func TestAmoroHistoryHandlersMapRealFieldsEmptyDataAndErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/ams/v1/tables/catalogs/catalog/dbs/analytics/tables/orders/optimizing-processes":
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[{"processId":"p-1","startTime":1700000000000,"optimizingType":"MINOR","status":"SUCCESS","failReason":null,"duration":1132,"finishTime":1700000001132,"inputFiles":{"fileCnt":5,"totalSize":17195},"outputFiles":{"fileCnt":1,"totalSize":5515},"summary":{"secret":"process-do-not-leak"}}],"total":1}}`))
		case "/api/ams/v1/tables/catalogs/catalog/dbs/analytics/tables/empty/optimizing-processes":
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[],"total":0}}`))
		case "/api/ams/v1/tables/catalogs/catalog/dbs/analytics/tables/orders/optimizing-processes/p-1/tasks":
			_, _ = w.Write([]byte(`{"code":200,"result":{"list":[{"taskId":42,"status":"SUCCESS","startTime":1700000000000,"endTime":1700000001000,"costTime":1000,"inputFiles":{"fileCnt":2,"totalSize":100},"outputFiles":{"fileCnt":1,"totalSize":40},"optimizerToken":"task-do-not-leak"}],"total":1}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	gin.SetMode(gin.TestMode)
	h := &Handler{amoro: service.NewAmoroService(config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"})}
	router := gin.New()
	router.GET("/api/v1/amoro/optimizing-processes", h.amoroOptimizingProcesses)
	router.GET("/api/v1/amoro/optimizing-tasks", h.amoroOptimizingTasks)

	processResponse := httptest.NewRecorder()
	router.ServeHTTP(processResponse, httptest.NewRequest(http.MethodGet, "/api/v1/amoro/optimizing-processes?catalog=catalog&database=analytics&table=orders&page=1&pageSize=20", nil))
	if processResponse.Code != http.StatusOK {
		t.Fatalf("process status = %d, body = %s", processResponse.Code, processResponse.Body.String())
	}
	var processBody struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(processResponse.Body.Bytes(), &processBody); err != nil {
		t.Fatalf("decode process: %v", err)
	}
	if processBody.Total != 1 || len(processBody.Items) != 1 ||
		processBody.Items[0]["processId"] != "p-1" ||
		processBody.Items[0]["optimizingType"] != "MINOR" ||
		processBody.Items[0]["status"] != "SUCCESS" ||
		processBody.Items[0]["startTime"] != "2023-11-14T22:13:20Z" ||
		processBody.Items[0]["endTime"] != "2023-11-14T22:13:21.132Z" ||
		processBody.Items[0]["durationMs"] != float64(1132) ||
		processBody.Items[0]["inputFileCount"] != float64(5) ||
		processBody.Items[0]["inputSize"] != float64(17195) ||
		processBody.Items[0]["outputFileCount"] != float64(1) ||
		processBody.Items[0]["outputSize"] != float64(5515) {
		t.Fatalf("process body = %s", processResponse.Body.String())
	}
	if strings.Contains(processResponse.Body.String(), "process-do-not-leak") || strings.Contains(processResponse.Body.String(), "summary") {
		t.Fatalf("process leaked summary: %s", processResponse.Body.String())
	}

	emptyResponse := httptest.NewRecorder()
	router.ServeHTTP(emptyResponse, httptest.NewRequest(http.MethodGet, "/api/v1/amoro/optimizing-processes?catalog=catalog&database=analytics&table=empty", nil))
	if emptyResponse.Code != http.StatusOK || !strings.Contains(emptyResponse.Body.String(), `"items":[]`) || !strings.Contains(emptyResponse.Body.String(), `"total":0`) {
		t.Fatalf("empty process status = %d, body = %s", emptyResponse.Code, emptyResponse.Body.String())
	}

	taskResponse := httptest.NewRecorder()
	router.ServeHTTP(taskResponse, httptest.NewRequest(http.MethodGet, "/api/v1/amoro/optimizing-tasks?catalog=catalog&database=analytics&table=orders&processId=p-1&page=1&pageSize=20", nil))
	if taskResponse.Code != http.StatusOK {
		t.Fatalf("task status = %d, body = %s", taskResponse.Code, taskResponse.Body.String())
	}
	var taskBody struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(taskResponse.Body.Bytes(), &taskBody); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	if taskBody.Total != 1 || len(taskBody.Items) != 1 ||
		taskBody.Items[0]["taskId"] != "42" ||
		taskBody.Items[0]["durationMs"] != float64(1000) ||
		taskBody.Items[0]["inputFileCount"] != float64(2) ||
		taskBody.Items[0]["outputFileCount"] != float64(1) {
		t.Fatalf("task body = %s", taskResponse.Body.String())
	}
	if strings.Contains(taskResponse.Body.String(), "task-do-not-leak") ||
		strings.Contains(taskResponse.Body.String(), "optimizerToken") ||
		strings.Contains(taskResponse.Body.String(), "summary") {
		t.Fatalf("task leaked sensitive fields: %s", taskResponse.Body.String())
	}

	errorCases := []struct {
		name string
		path string
		want int
	}{
		{name: "unconfigured catalog", path: "/api/v1/amoro/optimizing-processes?catalog=other&database=analytics&table=orders", want: http.StatusBadRequest},
		{name: "missing table", path: "/api/v1/amoro/optimizing-processes?catalog=catalog&database=analytics", want: http.StatusBadRequest},
		{name: "invalid page", path: "/api/v1/amoro/optimizing-processes?catalog=catalog&database=analytics&table=orders&page=0", want: http.StatusBadRequest},
		{name: "invalid pageSize", path: "/api/v1/amoro/optimizing-tasks?catalog=catalog&database=analytics&table=orders&processId=p-1&pageSize=501", want: http.StatusBadRequest},
		{name: "missing processId", path: "/api/v1/amoro/optimizing-tasks?catalog=catalog&database=analytics&table=orders", want: http.StatusBadRequest},
	}
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", response.Code, tc.want, response.Body.String())
			}
			if strings.Contains(response.Body.String(), server.URL) {
				t.Fatalf("error leaked upstream URL: %s", response.Body.String())
			}
		})
	}
}

func TestAmoroWriteHandlersRequireSuperAdminAndSubmitChanges(t *testing.T) {
	var writeCalls []string
	var updatePayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/ams/v1/optimize/resourceGroups":
			_, _ = w.Write([]byte(`{"code":200,"result":[{"resourceGroup":{"name":"default","container":"local","properties":{"memory":"1024","secret-key":"keep-secret"}}}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/ams/v1/optimize/resourceGroups":
			writeCalls = append(writeCalls, "create-group")
			_, _ = w.Write([]byte(`{"code":200,"result":"created"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/ams/v1/optimize/resourceGroups":
			writeCalls = append(writeCalls, "update-group")
			_ = json.NewDecoder(r.Body).Decode(&updatePayload)
			_, _ = w.Write([]byte(`{"code":200,"result":"updated"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/ams/v1/optimize/resourceGroups/default/delete/check":
			_, _ = w.Write([]byte(`{"code":200,"result":true}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/ams/v1/optimize/resourceGroups/default":
			writeCalls = append(writeCalls, "delete-group")
			_, _ = w.Write([]byte(`{"code":200,"result":"deleted"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/ams/v1/optimize/optimizers":
			writeCalls = append(writeCalls, "create-optimizer")
			_, _ = w.Write([]byte(`{"code":200,"result":"success to create optimizer"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	gin.SetMode(gin.TestMode)
	h := &Handler{amoro: service.NewAmoroService(config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"})}
	router := gin.New()
	router.GET("/api/v1/amoro/optimizer-groups", h.amoroOptimizerGroups)
	router.POST("/api/v1/amoro/optimizer-groups", h.amoroCreateOptimizerGroup)
	router.PUT("/api/v1/amoro/optimizer-groups/:id", h.amoroUpdateOptimizerGroup)
	router.DELETE("/api/v1/amoro/optimizer-groups/:id", h.amoroDeleteOptimizerGroup)
	router.POST("/api/v1/amoro/optimizers", h.amoroCreateOptimizer)

	requests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "create group", method: http.MethodPost, path: "/api/v1/amoro/optimizer-groups", body: `{"name":"newgroup","container":"local","properties":{}}`},
		{name: "update group", method: http.MethodPut, path: "/api/v1/amoro/optimizer-groups/default", body: `{"name":"default","container":"local","properties":{}}`},
		{name: "delete group", method: http.MethodDelete, path: "/api/v1/amoro/optimizer-groups/default"},
		{name: "create optimizer", method: http.MethodPost, path: "/api/v1/amoro/optimizers", body: `{"optimizerGroup":"default","parallelism":4}`},
	}

	unauthenticated := gin.New()
	unauthenticated.POST("/api/v1/amoro/optimizers", h.amoroCreateOptimizer)
	unauthResponse := httptest.NewRecorder()
	unauthRequest := httptest.NewRequest(http.MethodPost, "/api/v1/amoro/optimizers", strings.NewReader(`{"optimizerGroup":"default","parallelism":4}`))
	unauthRequest.Header.Set("Content-Type", "application/json")
	unauthenticated.ServeHTTP(unauthResponse, unauthRequest)
	if unauthResponse.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, body = %s", unauthResponse.Code, unauthResponse.Body.String())
	}

	for _, role := range []domain.GlobalRole{domain.GlobalRoleUser, domain.GlobalRoleSuperAdmin} {
		t.Run(string(role), func(t *testing.T) {
			roleRouter := gin.New()
			roleRouter.Use(func(c *gin.Context) {
				c.Set(currentAuthContextKey, service.AuthContext{GlobalRole: role})
			})
			roleRouter.GET("/api/v1/amoro/optimizer-groups", h.amoroOptimizerGroups)
			roleRouter.POST("/api/v1/amoro/optimizer-groups", h.amoroCreateOptimizerGroup)
			roleRouter.PUT("/api/v1/amoro/optimizer-groups/:id", h.amoroUpdateOptimizerGroup)
			roleRouter.DELETE("/api/v1/amoro/optimizer-groups/:id", h.amoroDeleteOptimizerGroup)
			roleRouter.POST("/api/v1/amoro/optimizers", h.amoroCreateOptimizer)
			before := len(writeCalls)
			for _, tc := range requests {
				var reader *strings.Reader
				if tc.body != "" {
					reader = strings.NewReader(tc.body)
				} else {
					reader = strings.NewReader("")
				}
				req := httptest.NewRequest(tc.method, tc.path, reader)
				if tc.body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				response := httptest.NewRecorder()
				roleRouter.ServeHTTP(response, req)
				if role != domain.GlobalRoleSuperAdmin {
					if response.Code != http.StatusForbidden {
						t.Fatalf("%s status = %d, want 403, body = %s", tc.name, response.Code, response.Body.String())
					}
					continue
				}
				switch tc.name {
				case "create group":
					if response.Code != http.StatusCreated {
						t.Fatalf("%s status = %d, body = %s", tc.name, response.Code, response.Body.String())
					}
				case "update group":
					if response.Code != http.StatusOK {
						t.Fatalf("%s status = %d, body = %s", tc.name, response.Code, response.Body.String())
					}
				case "delete group":
					if response.Code != http.StatusNoContent {
						t.Fatalf("%s status = %d, body = %s", tc.name, response.Code, response.Body.String())
					}
				case "create optimizer":
					if response.Code != http.StatusAccepted {
						t.Fatalf("%s status = %d, body = %s", tc.name, response.Code, response.Body.String())
					}
					if !strings.Contains(response.Body.String(), `"status":"submitted"`) {
						t.Fatalf("create optimizer body = %s", response.Body.String())
					}
				}
			}
			if role != domain.GlobalRoleSuperAdmin {
				if len(writeCalls) != before {
					t.Fatalf("non-super-admin reached AMS writes: %#v", writeCalls)
				}
				return
			}
			if len(writeCalls) != before+4 {
				t.Fatalf("write calls = %#v, want 4 new writes", writeCalls)
			}
			properties, _ := updatePayload["properties"].(map[string]any)
			if properties["secret-key"] != "keep-secret" || properties["memory"] != "1024" {
				t.Fatalf("group update wiped existing properties: %#v", updatePayload)
			}
		})
	}

	invalidCases := []struct {
		name string
		body string
	}{
		{name: "invalid json", body: `{"optimizerGroup":`},
		{name: "zero parallelism", body: `{"optimizerGroup":"default","parallelism":0}`},
		{name: "all group", body: `{"optimizerGroup":"all","parallelism":4}`},
		{name: "invalid group", body: `{"optimizerGroup":"bad group","parallelism":4}`},
	}
	superRouter := gin.New()
	superRouter.Use(func(c *gin.Context) {
		c.Set(currentAuthContextKey, service.AuthContext{GlobalRole: domain.GlobalRoleSuperAdmin})
	})
	superRouter.POST("/api/v1/amoro/optimizers", h.amoroCreateOptimizer)
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			before := len(writeCalls)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/amoro/optimizers", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			superRouter.ServeHTTP(response, req)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400, body = %s", response.Code, response.Body.String())
			}
			if len(writeCalls) != before {
				t.Fatalf("invalid request reached AMS writes: %#v", writeCalls)
			}
		})
	}
}

func TestAmoroNewRoutesReturn501WithoutService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &Handler{}
	router.GET("/api/v1/amoro/optimizers", h.amoroOptimizers)
	router.POST("/api/v1/amoro/optimizers", h.amoroCreateOptimizer)
	router.GET("/api/v1/amoro/optimizing-processes", h.amoroOptimizingProcesses)
	router.GET("/api/v1/amoro/optimizing-tasks", h.amoroOptimizingTasks)
	cases := []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/api/v1/amoro/optimizers"},
		{method: http.MethodPost, path: "/api/v1/amoro/optimizers"},
		{method: http.MethodGet, path: "/api/v1/amoro/optimizing-processes"},
		{method: http.MethodGet, path: "/api/v1/amoro/optimizing-tasks"},
	}
	for _, tc := range cases {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, nil))
		if response.Code != http.StatusNotImplemented {
			t.Fatalf("%s %s status = %d, want 501, body = %s", tc.method, tc.path, response.Code, response.Body.String())
		}
	}
}

func TestAmoroReleaseOptimizerHandler(t *testing.T) {
	var calls []string
	failAMS := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if failAMS {
			http.Error(w, "upstream secret failure", http.StatusInternalServerError)
			return
		}
		if r.Method != http.MethodDelete || r.URL.Path != "/api/ams/v1/optimize/optimizers/job-123" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	gin.SetMode(gin.TestMode)
	h := &Handler{amoro: service.NewAmoroService(config.Config{AmoroRestURI: server.URL, AmoroWarehouse: "catalog"})}

	newRouter := func(role domain.GlobalRole) *gin.Engine {
		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Set(currentAuthContextKey, service.AuthContext{GlobalRole: role})
		})
		router.DELETE("/api/v1/amoro/optimizers/:resourceId", h.amoroReleaseOptimizer)
		return router
	}
	deleteRequest := func(router *gin.Engine, resourceID string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/api/v1/amoro/optimizers/"+resourceID, nil))
		return response
	}
	super := newRouter(domain.GlobalRoleSuperAdmin)

	response := deleteRequest(super, "job-123")
	if response.Code != http.StatusNoContent {
		t.Fatalf("release status = %d, want 204, body = %s", response.Code, response.Body.String())
	}
	if len(calls) != 1 || calls[0] != "DELETE /api/ams/v1/optimize/optimizers/job-123" {
		t.Fatalf("AMS calls = %#v, want one DELETE for job-123", calls)
	}

	before := len(calls)
	response = deleteRequest(newRouter(domain.GlobalRoleUser), "job-123")
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-super-admin status = %d, want 403, body = %s", response.Code, response.Body.String())
	}
	for _, resourceID := range []string{"%2e%2e", "bad%20id", "bad%25id"} {
		response = deleteRequest(super, resourceID)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid resource ID %q status = %d, want 400, body = %s", resourceID, response.Code, response.Body.String())
		}
	}
	if len(calls) != before {
		t.Fatalf("blocked requests reached AMS: %#v", calls)
	}

	failAMS = true
	response = deleteRequest(super, "job-123")
	if response.Code != http.StatusBadGateway {
		t.Fatalf("AMS failure status = %d, want 502, body = %s", response.Code, response.Body.String())
	}
	if len(calls) != before+1 {
		t.Fatalf("AMS failure calls = %#v, want one new attempt", calls)
	}
	if strings.Contains(response.Body.String(), "upstream secret failure") {
		t.Fatalf("AMS failure leaked upstream body: %s", response.Body.String())
	}
}
