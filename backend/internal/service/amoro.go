package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/config"
)

// AmoroService is the server-side adapter used by the Amoro API proxy.
// Catalog metadata and optimizer resource groups are read/written through AMS,
// while databases and tables use Amoro's Iceberg REST Catalog API.
type AmoroService struct {
	cfg         config.Config
	baseURL     string
	restBaseURL string
	client      *http.Client
}

type AmoroCatalogInfo struct {
	Name           string         `json:"name"`
	OptimizerGroup string         `json:"optimizerGroup,omitempty"`
	Format         string         `json:"format,omitempty"`
	Properties     map[string]any `json:"properties,omitempty"`
}

type AmoroTableInfo struct {
	Catalog        string `json:"catalog"`
	Database       string `json:"database"`
	Table          string `json:"table"`
	OptimizerGroup string `json:"optimizerGroup,omitempty"`
	Status         string `json:"status,omitempty"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
}

type AmoroGroupInfo struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Status         string            `json:"status,omitempty"`
	Container      string            `json:"container,omitempty"`
	Properties     map[string]string `json:"properties,omitempty"`
	OptimizerCount int               `json:"optimizerCount,omitempty"`
	TableCount     int               `json:"tableCount,omitempty"`
	UpdatedAt      string            `json:"updatedAt,omitempty"`
}

type AmoroGroupMutation struct {
	Name       string            `json:"name"`
	Container  string            `json:"container"`
	Properties map[string]string `json:"properties,omitempty"`
}

type AmoroOverview struct {
	Catalog AmoroCatalogInfo `json:"catalog"`
	Groups  []AmoroGroupInfo `json:"groups"`
	Tables  []AmoroTableInfo `json:"tables"`
}

type amsEnvelope struct {
	Code    *int            `json:"code"`
	Message string          `json:"message"`
	Result  json.RawMessage `json:"result"`
}

func NewAmoroService(cfg config.Config) *AmoroService {
	return &AmoroService{
		cfg:         cfg,
		baseURL:     amsBaseURL(cfg.AmoroRestURI),
		restBaseURL: icebergRESTBaseURL(cfg.AmoroRestURI),
		client:      &http.Client{Timeout: 15 * time.Second},
	}
}

// amoroOrigin strips a known API suffix and returns the service origin.
func amoroOrigin(value string) string {
	base := strings.TrimRight(strings.TrimSpace(value), "/")
	for _, suffix := range []string{"/api/iceberg/rest/v1", "/api/iceberg/rest", "/api/ams/v1"} {
		if strings.HasSuffix(base, suffix) {
			return strings.TrimRight(strings.TrimSuffix(base, suffix), "/")
		}
	}
	return base
}

func amsBaseURL(restURI string) string {
	origin := amoroOrigin(restURI)
	if origin == "" {
		return ""
	}
	return origin + "/api/ams/v1"
}

func icebergRESTBaseURL(restURI string) string {
	base := strings.TrimRight(strings.TrimSpace(restURI), "/")
	if base == "" {
		return ""
	}
	if strings.HasSuffix(base, "/v1") {
		return base
	}
	if strings.HasSuffix(base, "/api/iceberg/rest") {
		return base + "/v1"
	}
	return base + "/api/iceberg/rest/v1"
}

func (s *AmoroService) Catalog(ctx context.Context) (AmoroCatalogInfo, error) {
	catalogName := strings.Trim(strings.TrimSpace(s.cfg.AmoroWarehouse), "/")
	if catalogName == "" {
		return AmoroCatalogInfo{}, errors.New("未配置 AMORO_WAREHOUSE")
	}

	var result any
	if err := s.getAMSResult(ctx, "/catalogs/"+url.PathEscape(catalogName), &result); err != nil {
		return AmoroCatalogInfo{}, err
	}
	catalogs := parseAmoroCatalogs(result)
	if len(catalogs) == 0 {
		return AmoroCatalogInfo{}, fmt.Errorf("Amoro catalog %q 响应为空", catalogName)
	}
	for _, catalog := range catalogs {
		if strings.EqualFold(catalog.Name, catalogName) {
			return catalog, nil
		}
	}
	return catalogs[0], nil
}

// Catalogs lists catalogs from Amoro AMS /api/ams/v1/catalogs.
func (s *AmoroService) Catalogs(ctx context.Context) ([]AmoroCatalogInfo, error) {
	var result any
	if err := s.getAMSResult(ctx, "/catalogs", &result); err != nil {
		return nil, err
	}
	catalogs := parseAmoroCatalogs(result)
	sort.Slice(catalogs, func(i, j int) bool { return catalogs[i].Name < catalogs[j].Name })
	return catalogs, nil
}

// Databases lists Iceberg REST namespaces beneath a catalog.
func (s *AmoroService) Databases(ctx context.Context, catalog string) ([]string, error) {
	catalog = strings.TrimSpace(catalog)
	if catalog == "" {
		return nil, errors.New("Amoro catalog 不能为空")
	}

	var result any
	path := "/catalogs/" + url.PathEscape(catalog) + "/namespaces"
	if err := s.getRESTResult(ctx, path, &result); err != nil {
		return nil, err
	}
	databases := parseAmoroDatabases(result)
	sort.Strings(databases)
	return databases, nil
}

// Tables lists Iceberg REST table identifiers beneath a database.
func (s *AmoroService) Tables(ctx context.Context, catalog string, database string) ([]AmoroTableInfo, error) {
	catalog = strings.TrimSpace(catalog)
	database = strings.TrimSpace(database)
	if catalog == "" || database == "" {
		return nil, errors.New("Amoro catalog 和 database 不能为空")
	}

	var result any
	path := "/catalogs/" + url.PathEscape(catalog) + "/namespaces/" + url.PathEscape(database) + "/tables"
	if err := s.getRESTResult(ctx, path, &result); err != nil {
		return nil, err
	}
	tables := parseAmoroTables(result, catalog, database)
	sort.Slice(tables, func(i, j int) bool { return tables[i].Table < tables[j].Table })
	return tables, nil
}

// OptimizerContainers lists the container types accepted by Amoro AMS.
func (s *AmoroService) OptimizerContainers(ctx context.Context) ([]string, error) {
	var result any
	if err := s.getAMSResult(ctx, "/optimize/containers/get", &result); err != nil {
		return nil, err
	}
	containers := parseAmoroContainers(result)
	sort.Strings(containers)
	return containers, nil
}

// OptimizerGroups lists Amoro resource groups. Resource groups are the AMS
// object exposed by /api/ams/v1/optimize/resourceGroups.
func (s *AmoroService) OptimizerGroups(ctx context.Context) ([]AmoroGroupInfo, error) {
	var result any
	if err := s.getAMSResult(ctx, "/optimize/resourceGroups", &result); err != nil {
		return nil, err
	}
	groups := parseAmoroGroups(result)
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
	return groups, nil
}

func (s *AmoroService) CreateOptimizerGroup(ctx context.Context, mutation AmoroGroupMutation) error {
	mutation = normalizeAmoroGroupMutation(mutation)
	if mutation.Name == "" || mutation.Container == "" {
		return errors.New("Amoro 优化组名称和容器不能为空")
	}
	_, err := s.mutateAMS(ctx, http.MethodPost, "/optimize/resourceGroups", mutation)
	return err
}

func (s *AmoroService) UpdateOptimizerGroup(ctx context.Context, mutation AmoroGroupMutation) error {
	mutation = normalizeAmoroGroupMutation(mutation)
	if mutation.Name == "" || mutation.Container == "" {
		return errors.New("Amoro 优化组名称和容器不能为空")
	}
	_, err := s.mutateAMS(ctx, http.MethodPut, "/optimize/resourceGroups", mutation)
	return err
}

func (s *AmoroService) DeleteOptimizerGroup(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("Amoro 优化组名称不能为空")
	}
	var allowed bool
	if err := s.getAMSResult(ctx, "/optimize/resourceGroups/"+url.PathEscape(name)+"/delete/check", &allowed); err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("Amoro 优化组 %q 当前不能删除", name)
	}
	_, err := s.mutateAMS(ctx, http.MethodDelete, "/optimize/resourceGroups/"+url.PathEscape(name), nil)
	return err
}

func normalizeAmoroGroupMutation(mutation AmoroGroupMutation) AmoroGroupMutation {
	mutation.Name = strings.TrimSpace(mutation.Name)
	mutation.Container = strings.TrimSpace(mutation.Container)
	if mutation.Properties == nil {
		mutation.Properties = map[string]string{}
	}
	return mutation
}

func (s *AmoroService) Overview(ctx context.Context) (AmoroOverview, error) {
	catalog, err := s.Catalog(ctx)
	if err != nil {
		return AmoroOverview{}, err
	}
	databases, err := s.Databases(ctx, catalog.Name)
	if err != nil {
		return AmoroOverview{}, err
	}
	tables := make([]AmoroTableInfo, 0)
	for _, database := range databases {
		items, listErr := s.Tables(ctx, catalog.Name, database)
		if listErr != nil {
			return AmoroOverview{}, listErr
		}
		for i := range items {
			items[i].OptimizerGroup = catalog.OptimizerGroup
		}
		tables = append(tables, items...)
	}
	groups, err := s.OptimizerGroups(ctx)
	if err != nil {
		return AmoroOverview{}, err
	}
	for i := range groups {
		for _, table := range tables {
			if table.OptimizerGroup == groups[i].Name {
				groups[i].TableCount++
			}
		}
	}
	return AmoroOverview{Catalog: catalog, Groups: groups, Tables: tables}, nil
}

func (s *AmoroService) mutateAMS(ctx context.Context, method string, path string, payload any) (string, error) {
	if s == nil || s.client == nil || strings.TrimSpace(s.baseURL) == "" {
		return "", errors.New("Amoro proxy 未配置")
	}
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return "", fmt.Errorf("编码 Amoro 请求: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(s.baseURL, "/")+"/"+strings.TrimLeft(path, "/"), body)
	if err != nil {
		return "", err
	}
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if strings.TrimSpace(s.cfg.AmoroUsername) != "" || s.cfg.AmoroPassword != "" {
		request.SetBasicAuth(strings.TrimSpace(s.cfg.AmoroUsername), s.cfg.AmoroPassword)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("请求 Amoro: %w", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return "", fmt.Errorf("读取 Amoro 响应: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("Amoro 返回 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var wrapper amsEnvelope
	if err := json.Unmarshal(responseBody, &wrapper); err != nil {
		return "", fmt.Errorf("解析 Amoro AMS 响应: %w", err)
	}
	if wrapper.Code != nil && *wrapper.Code != 0 && *wrapper.Code != http.StatusOK {
		return "", fmt.Errorf("Amoro AMS 请求失败: %s", wrapper.Message)
	}
	return strings.TrimSpace(string(wrapper.Result)), nil
}

func (s *AmoroService) getAMSResult(ctx context.Context, path string, target any) error {
	return s.getResult(ctx, s.baseURL, path, target, true)
}

func (s *AmoroService) getRESTResult(ctx context.Context, path string, target any) error {
	return s.getResult(ctx, s.restBaseURL, path, target, false)
}

func (s *AmoroService) getResult(ctx context.Context, baseURL string, path string, target any, envelope bool) error {
	if s == nil || s.client == nil || strings.TrimSpace(baseURL) == "" {
		return errors.New("Amoro proxy 未配置")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/"+strings.TrimLeft(path, "/"), nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if strings.TrimSpace(s.cfg.AmoroUsername) != "" || s.cfg.AmoroPassword != "" {
		request.SetBasicAuth(strings.TrimSpace(s.cfg.AmoroUsername), s.cfg.AmoroPassword)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("请求 Amoro: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("读取 Amoro 响应: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Amoro 返回 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	if !envelope {
		if len(strings.TrimSpace(string(body))) == 0 || strings.TrimSpace(string(body)) == "null" {
			return nil
		}
		if err := json.Unmarshal(body, target); err != nil {
			return fmt.Errorf("解析 Amoro REST 数据: %w", err)
		}
		return nil
	}

	var wrapper amsEnvelope
	if err := json.Unmarshal(body, &wrapper); err == nil && len(wrapper.Result) > 0 {
		if wrapper.Code != nil && *wrapper.Code != 0 && *wrapper.Code != http.StatusOK {
			return fmt.Errorf("Amoro AMS 请求失败: %s", wrapper.Message)
		}
		if string(wrapper.Result) == "null" {
			return nil
		}
		if err := json.Unmarshal(wrapper.Result, target); err != nil {
			return fmt.Errorf("解析 Amoro AMS 数据: %w", err)
		}
		return nil
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("解析 Amoro AMS 响应: %w", err)
	}
	return nil
}

func parseAmoroCatalogs(value any) []AmoroCatalogInfo {
	if nested, ok := amoroListValue(value, "catalogs", "items", "list", "data"); ok {
		value = nested
	}
	var result []AmoroCatalogInfo
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			if catalog, ok := parseAmoroCatalog(item); ok {
				result = append(result, catalog)
			}
		}
	case map[string]any:
		if catalog, ok := parseAmoroCatalog(typed); ok {
			result = append(result, catalog)
		}
	}
	return result
}

func parseAmoroCatalog(value any) (AmoroCatalogInfo, bool) {
	item, ok := value.(map[string]any)
	if !ok {
		if name, ok := value.(string); ok && strings.TrimSpace(name) != "" {
			return AmoroCatalogInfo{Name: strings.TrimSpace(name), Format: "ICEBERG"}, true
		}
		return AmoroCatalogInfo{}, false
	}
	name := amoroString(item, "name", "catalogName", "catalog")
	if name == "" {
		return AmoroCatalogInfo{}, false
	}
	format := amoroString(item, "format", "tableFormat")
	if format == "" {
		if values, ok := item["tableFormatList"].([]any); ok && len(values) > 0 {
			format = strings.TrimSpace(fmt.Sprint(values[0]))
		}
	}
	if format == "" {
		format = "ICEBERG"
	}
	properties, _ := item["properties"].(map[string]any)
	return AmoroCatalogInfo{
		Name:           name,
		OptimizerGroup: amoroString(item, "optimizerGroup", "optimizerGroupName"),
		Format:         format,
		Properties:     properties,
	}, true
}

func parseAmoroDatabases(value any) []string {
	if nested, ok := amoroListValue(value, "namespaces", "databases", "items", "list", "data"); ok {
		value = nested
	}
	seen := map[string]struct{}{}
	result := make([]string, 0)
	var visit func(any)
	visit = func(item any) {
		switch typed := item.(type) {
		case []any:
			allScalar := true
			for _, part := range typed {
				if _, ok := part.(string); !ok {
					allScalar = false
					break
				}
			}
			if len(typed) > 0 && allScalar {
				parts := make([]string, 0, len(typed))
				for _, part := range typed {
					if text := strings.TrimSpace(fmt.Sprint(part)); text != "" && text != "<nil>" {
						parts = append(parts, text)
					}
				}
				if len(parts) > 0 {
					name := strings.Join(parts, ".")
					if _, exists := seen[name]; !exists {
						seen[name] = struct{}{}
						result = append(result, name)
					}
					return
				}
			}
			for _, nested := range typed {
				visit(nested)
			}
		case string:
			if name := strings.TrimSpace(typed); name != "" {
				if _, exists := seen[name]; !exists {
					seen[name] = struct{}{}
					result = append(result, name)
				}
			}
		case map[string]any:
			if nested, ok := typed["namespace"]; ok {
				visit(nested)
				return
			}
			name := amoroString(typed, "name", "database", "namespace")
			if name != "" {
				visit(name)
			}
		}
	}
	visit(value)
	return result
}

func parseAmoroTables(value any, catalog string, database string) []AmoroTableInfo {
	if nested, ok := amoroListValue(value, "identifiers", "tables", "items", "list", "data"); ok {
		value = nested
	}
	result := make([]AmoroTableInfo, 0)
	if rows, ok := value.([]any); ok {
		for _, row := range rows {
			name := ""
			namespace := database
			switch typed := row.(type) {
			case string:
				name = strings.TrimSpace(typed)
			case map[string]any:
				if nested, ok := typed["identifier"]; ok {
					parsed := parseAmoroTables(nested, catalog, database)
					result = append(result, parsed...)
					continue
				}
				name = amoroString(typed, "name", "table", "tableName")
				if rawNamespace, ok := typed["namespace"]; ok {
					namespaces := parseAmoroDatabases(rawNamespace)
					if len(namespaces) > 0 {
						namespace = namespaces[0]
					}
				}
			}
			if name == "" {
				continue
			}
			result = append(result, AmoroTableInfo{
				Catalog:   catalog,
				Database:  namespace,
				Table:     name,
				Status:    "success",
				UpdatedAt: time.Now().UTC().Format(time.RFC3339),
			})
		}
	}
	return result
}

func parseAmoroContainers(value any) []string {
	result := make([]string, 0)
	seen := make(map[string]struct{})
	var visit func(any)
	visit = func(item any) {
		switch typed := item.(type) {
		case string:
			if container := strings.TrimSpace(typed); container != "" {
				if _, exists := seen[container]; !exists {
					seen[container] = struct{}{}
					result = append(result, container)
				}
			}
		case []any:
			for _, nested := range typed {
				visit(nested)
			}
		case map[string]any:
			for _, key := range []string{"containers", "items", "list", "data"} {
				if nested, exists := typed[key]; exists && nested != nil {
					visit(nested)
					return
				}
			}
			for _, key := range []string{"name", "container", "type", "value"} {
				if nested, exists := typed[key]; exists {
					switch nested.(type) {
					case string:
						visit(nested)
						return
					}
				}
			}
		}
	}
	visit(value)
	return result
}

func parseAmoroGroups(value any) []AmoroGroupInfo {
	if nested, ok := amoroListValue(value, "resourceGroups", "groups", "items", "list", "data"); ok {
		value = nested
	}
	result := make([]AmoroGroupInfo, 0)
	rows, ok := value.([]any)
	if !ok {
		if item, exists := value.(map[string]any); exists {
			rows = []any{item}
		}
	}
	for _, row := range rows {
		item, ok := row.(map[string]any)
		if !ok {
			continue
		}
		if nested, ok := item["resourceGroup"]; ok {
			if nestedItem, ok := nested.(map[string]any); ok {
				item = mergeAmoroGroupMaps(item, nestedItem)
			}
		}
		name := amoroString(item, "name", "groupName", "resourceGroupName")
		if name == "" {
			continue
		}
		status := strings.ToLower(amoroString(item, "status", "state"))
		if status == "" {
			if enabled, ok := item["enabled"].(bool); ok && !enabled {
				status = "paused"
			} else {
				status = "running"
			}
		}
		properties := map[string]string{}
		if rawProperties, ok := item["properties"].(map[string]any); ok {
			for key, value := range rawProperties {
				properties[key] = fmt.Sprint(value)
			}
		}
		result = append(result, AmoroGroupInfo{
			ID:             firstNonEmptyString(amoroString(item, "id", "resourceGroupId"), "amoro-group-"+name),
			Name:           name,
			Status:         status,
			Container:      amoroString(item, "container"),
			Properties:     properties,
			OptimizerCount: amoroInt(item, "optimizerCount", "optimizers", "count"),
			TableCount:     amoroInt(item, "tableCount", "tables"),
			UpdatedAt:      firstNonEmptyString(amoroString(item, "updatedAt", "updateTime", "lastModifiedTime"), time.Now().UTC().Format(time.RFC3339)),
		})
	}
	return result
}

func mergeAmoroGroupMaps(outer map[string]any, nested map[string]any) map[string]any {
	merged := make(map[string]any, len(outer)+len(nested))
	for key, value := range nested {
		merged[key] = value
	}
	for key, value := range outer {
		merged[key] = value
	}
	return merged
}

func amoroListValue(value any, keys ...string) (any, bool) {
	item, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	for _, key := range keys {
		if nested, exists := item[key]; exists && nested != nil {
			return nested, true
		}
	}
	return nil, false
}

func amoroString(item map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := item[key]; ok && value != nil {
			if text := strings.TrimSpace(fmt.Sprint(value)); text != "" && text != "<nil>" {
				return text
			}
		}
	}
	return ""
}

func amoroInt(item map[string]any, keys ...string) int {
	for _, key := range keys {
		value, ok := item[key]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return int(typed)
		case int:
			return typed
		case json.Number:
			if parsed, err := typed.Int64(); err == nil {
				return int(parsed)
			}
		case []any:
			return len(typed)
		}
	}
	return 0
}
