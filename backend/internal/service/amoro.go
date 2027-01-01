package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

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
	PendingFileCount *int64 `json:"pendingFileCount,omitempty"`
	PendingFileSize  *int64 `json:"pendingFileSize,omitempty"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
}

type AmoroGroupInfo struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Status         string            `json:"status,omitempty"`
	Container      string            `json:"container,omitempty"`
	Properties     map[string]string `json:"properties"`
	OptimizerCount *int              `json:"optimizerCount,omitempty"`
	TableCount     int               `json:"tableCount"`
	UpdatedAt      string            `json:"updatedAt,omitempty"`
}

type AmoroGroupMutation struct {
	Name       string            `json:"name"`
	Container  string            `json:"container"`
	Properties map[string]string `json:"properties,omitempty"`
}

type AmoroOverview struct {
	Catalog  AmoroCatalogInfo `json:"catalog"`
	Groups   []AmoroGroupInfo `json:"groups"`
	Tables   []AmoroTableInfo `json:"tables"`
	Warnings []string         `json:"warnings,omitempty"`
}

type AmoroOptimizerInfo struct {
	Group       string `json:"group"`
	Container   string `json:"container,omitempty"`
	Parallelism *int   `json:"parallelism,omitempty"`
	MemoryMb    *int64 `json:"memoryMb,omitempty"`
	StartTime   string `json:"startTime,omitempty"`
	TouchTime   string `json:"touchTime,omitempty"`
	ResourceID  string `json:"resourceId,omitempty"`
}

type AmoroOptimizerPage struct {
	Items []AmoroOptimizerInfo `json:"items"`
	Total int                  `json:"total"`
}

type AmoroOptimizingProcessInfo struct {
	ProcessID       string `json:"processId"`
	OptimizingType  string `json:"optimizingType,omitempty"`
	Status          string `json:"status,omitempty"`
	StartTime       string `json:"startTime,omitempty"`
	EndTime         string `json:"endTime,omitempty"`
	DurationMs      *int64 `json:"durationMs,omitempty"`
	InputFileCount  *int64 `json:"inputFileCount,omitempty"`
	InputSize       *int64 `json:"inputSize,omitempty"`
	OutputFileCount *int64 `json:"outputFileCount,omitempty"`
	OutputSize      *int64 `json:"outputSize,omitempty"`
	FailReason      string `json:"failReason,omitempty"`
}

type AmoroOptimizingProcessPage struct {
	Items []AmoroOptimizingProcessInfo `json:"items"`
	Total int                          `json:"total"`
}

type AmoroOptimizingTaskInfo struct {
	TaskID          string `json:"taskId"`
	OptimizingType  string `json:"optimizingType,omitempty"`
	Status          string `json:"status,omitempty"`
	StartTime       string `json:"startTime,omitempty"`
	EndTime         string `json:"endTime,omitempty"`
	DurationMs      *int64 `json:"durationMs,omitempty"`
	InputFileCount  *int64 `json:"inputFileCount,omitempty"`
	InputSize       *int64 `json:"inputSize,omitempty"`
	OutputFileCount *int64 `json:"outputFileCount,omitempty"`
	OutputSize      *int64 `json:"outputSize,omitempty"`
	FailReason      string `json:"failReason,omitempty"`
}

type AmoroOptimizingTaskPage struct {
	Items []AmoroOptimizingTaskInfo `json:"items"`
	Total int                       `json:"total"`
}

type amsEnvelope struct {
	Code    *int            `json:"code"`
	Message string          `json:"message"`
	Result  json.RawMessage `json:"result"`
}

var amoroGroupNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,50}$`)

const (
	amoroPaginationDefaultPageSize = 20
	amoroPaginationMaxPageSize     = 500
	amoroOptimizerMaxParallelism   = 10000
	amoroOverviewPageSize          = 100
	amoroOverviewMaxPages          = 1000
)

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

func (s *AmoroService) configuredCatalog() (string, error) {
	if s == nil {
		return "", errors.New("Amoro proxy 未配置")
	}
	catalogName := strings.Trim(strings.TrimSpace(s.cfg.AmoroWarehouse), "/")
	if catalogName == "" {
		return "", errors.New("未配置 AMORO_WAREHOUSE")
	}
	return catalogName, nil
}

func validateAmoroPathSegment(label string, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("Amoro %s 不能为空", label)
	}
	if value == "." || value == ".." || len(value) > 255 ||
		strings.ContainsAny(value, "/\\\x00\r\n\t") {
		return "", fmt.Errorf("Amoro %s 无效", label)
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("Amoro %s 无效", label)
		}
	}
	return value, nil
}

func validateAmoroGroupName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("Amoro 优化组名称不能为空")
	}
	if !amoroGroupNamePattern.MatchString(value) {
		return "", errors.New("Amoro 优化组名称无效")
	}
	return value, nil
}

func validateAmoroResourceID(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", errors.New("Amoro 资源 ID 不能为空")
	}
	if value != strings.TrimSpace(value) || value == "." || value == ".." || len(value) > 255 ||
		strings.ContainsAny(value, "/\\%?#\x00\r\n\t") {
		return "", errors.New("Amoro 资源 ID 无效")
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return "", errors.New("Amoro 资源 ID 无效")
		}
	}
	return value, nil
}

func validateAmoroPagination(page int, pageSize int) error {
	if page < 1 {
		return errors.New("Amoro 分页参数 page 无效")
	}
	if pageSize < 1 || pageSize > amoroPaginationMaxPageSize {
		return errors.New("Amoro 分页参数 pageSize 无效")
	}
	return nil
}

func (s *AmoroService) requireConfiguredCatalog(catalog string) (string, error) {
	catalog, err := validateAmoroPathSegment("catalog", catalog)
	if err != nil {
		return "", err
	}
	configured, err := s.configuredCatalog()
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(catalog, configured) {
		return "", errors.New("Amoro catalog 不在当前配置范围内")
	}
	return catalog, nil
}

// AuthorizeAmoroWrite enforces that Amoro write APIs are limited to super admins.
func AuthorizeAmoroWrite(auth AuthContext) error {
	return requireSuperAdmin(auth)
}

func (s *AmoroService) Catalog(ctx context.Context) (AmoroCatalogInfo, error) {
	catalogName, err := s.configuredCatalog()
	if err != nil {
		return AmoroCatalogInfo{}, err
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
	var err error
	catalog, err = validateAmoroPathSegment("catalog", catalog)
	if err != nil {
		return nil, err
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
	var err error
	catalog, err = validateAmoroPathSegment("catalog", catalog)
	if err != nil {
		return nil, err
	}
	database, err = validateAmoroPathSegment("database", database)
	if err != nil {
		return nil, err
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
	if _, err := validateAmoroGroupName(mutation.Name); err != nil {
		return err
	}
	if _, err := validateAmoroPathSegment("容器", mutation.Container); err != nil {
		return err
	}
	_, err := s.mutateAMS(ctx, http.MethodPost, "/optimize/resourceGroups", mutation)
	return err
}

func (s *AmoroService) UpdateOptimizerGroup(ctx context.Context, mutation AmoroGroupMutation) error {
	mutation = normalizeAmoroGroupMutation(mutation)
	if _, err := validateAmoroGroupName(mutation.Name); err != nil {
		return err
	}
	if _, err := validateAmoroPathSegment("容器", mutation.Container); err != nil {
		return err
	}
	existing, err := s.optimizerGroupRawProperties(ctx, mutation.Name)
	if err != nil {
		return err
	}
	mutation.Properties = mergeAmoroGroupProperties(existing, mutation.Properties)
	_, err = s.mutateAMS(ctx, http.MethodPut, "/optimize/resourceGroups", mutation)
	return err
}

func (s *AmoroService) DeleteOptimizerGroup(ctx context.Context, name string) error {
	var err error
	name, err = validateAmoroGroupName(name)
	if err != nil {
		return err
	}
	var allowed bool
	if err := s.getAMSResult(ctx, "/optimize/resourceGroups/"+url.PathEscape(name)+"/delete/check", &allowed); err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("Amoro 优化组 %q 当前不能删除", name)
	}
	_, err = s.mutateAMS(ctx, http.MethodDelete, "/optimize/resourceGroups/"+url.PathEscape(name), nil)
	return err
}

func normalizeAmoroGroupMutation(mutation AmoroGroupMutation) AmoroGroupMutation {
	mutation.Name = strings.TrimSpace(mutation.Name)
	mutation.Container = strings.TrimSpace(mutation.Container)
	properties := make(map[string]string, len(mutation.Properties))
	for key, value := range mutation.Properties {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		properties[key] = strings.TrimSpace(value)
	}
	mutation.Properties = properties
	return mutation
}

func mergeAmoroGroupProperties(existing map[string]string, incoming map[string]string) map[string]string {
	merged := make(map[string]string, len(existing)+len(incoming))
	for key, value := range existing {
		merged[key] = value
	}
	for key, value := range incoming {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		if value == amoroMaskedPropertyValue {
			if _, ok := merged[key]; ok {
				continue
			}
			continue
		}
		merged[key] = value
	}
	return merged
}

func (s *AmoroService) optimizerGroupRawProperties(ctx context.Context, name string) (map[string]string, error) {
	var result any
	if err := s.getAMSResult(ctx, "/optimize/resourceGroups", &result); err != nil {
		return nil, err
	}
	rowsValue := result
	if nested, ok := amoroListValue(result, "resourceGroups", "groups", "items", "list", "data"); ok {
		rowsValue = nested
	}
	rows, ok := rowsValue.([]any)
	if !ok {
		if item, isMap := rowsValue.(map[string]any); isMap {
			rows = []any{item}
		}
	}
	for _, row := range rows {
		item, ok := row.(map[string]any)
		if !ok {
			continue
		}
		if nested, ok := item["resourceGroup"].(map[string]any); ok {
			item = mergeAmoroGroupMaps(item, nested)
		}
		groupName, ok := amoroStringField(item, "name", "groupName", "resourceGroupName")
		if !ok || strings.TrimSpace(groupName) != name {
			continue
		}
		properties := map[string]string{}
		if rawProperties, ok := item["properties"].(map[string]any); ok {
			for key, value := range rawProperties {
				key = strings.TrimSpace(key)
				if key == "" || value == nil {
					continue
				}
				if text := strings.TrimSpace(fmt.Sprint(value)); text != "" && text != "<nil>" {
					properties[key] = text
				}
			}
		}
		return properties, nil
	}
	return map[string]string{}, nil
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
	tableIndex := make(map[string]int)
	for _, database := range databases {
		items, listErr := s.Tables(ctx, catalog.Name, database)
		if listErr != nil {
			return AmoroOverview{}, listErr
		}
		for i := range items {
			items[i].OptimizerGroup = ""
			items[i].Status = "unknown"
			items[i].UpdatedAt = ""
			items[i].PendingFileCount = nil
			items[i].PendingFileSize = nil
			tableIndex[amoroTableKey(items[i].Catalog, items[i].Database, items[i].Table)] = len(tables)
			tables = append(tables, items[i])
		}
	}
	groups, err := s.OptimizerGroups(ctx)
	if err != nil {
		return AmoroOverview{}, err
	}
	warnings := make([]string, 0)
	for i := range groups {
		group := &groups[i]
		group.UpdatedAt = ""
		group.TableCount = 0
		group.OptimizerCount = nil
		rawStatus := strings.ToLower(strings.TrimSpace(group.Status))
		if rawStatus == "" {
			rawStatus = "unknown"
		}

		tablePage := 1
		seenTables := 0
		for {
			path := "/optimize/optimizerGroups/" + url.PathEscape(group.Name) + "/tables?page=" + strconv.Itoa(tablePage) +
				"&pageSize=" + strconv.Itoa(amoroOverviewPageSize)
			pageResult, pageErr := s.fetchAMSPage(ctx, path)
			if pageErr != nil {
				warnings = append(warnings, fmt.Sprintf("优化组 %s 数据表状态加载失败", group.Name))
				break
			}
			if tablePage == 1 {
				group.TableCount = pageResult.total
			}
			for _, rawItem := range pageResult.items {
				s.applyOverviewGroupTable(tableIndex, tables, rawItem)
			}
			seenTables += len(pageResult.items)
			if len(pageResult.items) == 0 || seenTables >= pageResult.total || tablePage >= amoroOverviewMaxPages {
				break
			}
			tablePage++
		}

		optimizerPath := "/optimize/optimizerGroups/" + url.PathEscape(group.Name) + "/optimizers?page=1&pageSize=1"
		optimizerPage, optimizerErr := s.fetchAMSPage(ctx, optimizerPath)
		if optimizerErr != nil {
			warnings = append(warnings, fmt.Sprintf("优化组 %s 优化器实例加载失败", group.Name))
			group.Status = rawStatus
		} else {
			count := optimizerPage.total
			group.OptimizerCount = &count
			if count == 0 {
				group.Status = "inactive"
			} else {
				group.Status = rawStatus
			}
		}
	}
	overview := AmoroOverview{Catalog: catalog, Groups: groups, Tables: tables}
	if len(warnings) > 0 {
		overview.Warnings = warnings
	}
	return overview, nil
}

func amoroTableKey(catalog, database, table string) string {
	return strings.ToLower(strings.TrimSpace(catalog)) + "\x00" +
		strings.ToLower(strings.TrimSpace(database)) + "\x00" +
		strings.ToLower(strings.TrimSpace(table))
}

func (s *AmoroService) applyOverviewGroupTable(tableIndex map[string]int, tables []AmoroTableInfo, rawItem any) {
	item, ok := rawItem.(map[string]any)
	if !ok {
		return
	}
	catalog, database, table := parseAmoroRuntimeTableID(item)
	if catalog == "" || database == "" || table == "" {
		return
	}
	index, found := tableIndex[amoroTableKey(catalog, database, table)]
	if !found {
		return
	}
	target := &tables[index]
	if groupName, ok := amoroStringField(item, "groupName", "optimizerGroup"); ok {
		target.OptimizerGroup = groupName
	}
	if rawStatus, ok := amoroStringField(item, "optimizeStatus", "status", "tableStatus"); ok {
		target.Status = normalizeAmoroTableStatus(rawStatus)
	} else {
		target.Status = "unknown"
	}
	if value, ok := amoroIntField(item, "fileCount", "pendingFileCount"); ok {
		target.PendingFileCount = &value
	}
	if value, ok := amoroIntField(item, "fileSize", "pendingFileSize"); ok {
		target.PendingFileSize = &value
	}
	if value, ok := amoroTimeField(item, "updatedAt", "statusUpdatedAt", "updateTime", "lastModifiedTime", "currentStatusStartTime", "statusStartTime"); ok {
		target.UpdatedAt = value
	} else {
		target.UpdatedAt = ""
	}
}

func parseAmoroRuntimeTableID(item map[string]any) (string, string, string) {
	catalog := ""
	database := ""
	table := ""
	if rawIdentifier, exists := item["tableIdentifier"]; exists && rawIdentifier != nil {
		switch identifier := rawIdentifier.(type) {
		case map[string]any:
			catalog, _ = amoroStringField(identifier, "catalog", "catalogName")
			database, _ = amoroStringField(identifier, "database", "db", "dbName")
			table, _ = amoroStringField(identifier, "tableName", "table", "name")
		}
	}
	if catalog == "" {
		catalog, _ = amoroStringField(item, "catalog", "catalogName")
	}
	if database == "" {
		database, _ = amoroStringField(item, "database", "db", "dbName")
	}
	if table == "" {
		table, _ = amoroStringField(item, "tableName", "table")
	}
	if (catalog == "" || database == "" || table == "") && table != "" {
		parts := strings.SplitN(table, ".", 3)
		if len(parts) == 3 {
			catalog, database, table = parts[0], parts[1], parts[2]
		}
	} else if (catalog == "" || database == "" || table == "") && table == "" {
		if qualified, ok := amoroStringField(item, "tableName"); ok {
			parts := strings.SplitN(qualified, ".", 3)
			if len(parts) == 3 {
				catalog, database, table = parts[0], parts[1], parts[2]
			}
		}
	}
	return strings.TrimSpace(catalog), strings.TrimSpace(database), strings.TrimSpace(table)
}

func normalizeAmoroTableStatus(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	value = strings.TrimSuffix(value, "_optimizing")
	switch value {
	case "pending", "idle", "planning", "major", "minor", "full", "committing":
		return value
	default:
		return "unknown"
	}
}

func (s *AmoroService) Optimizers(ctx context.Context, group string, page int, pageSize int) (AmoroOptimizerPage, error) {
	if err := validateAmoroPagination(page, pageSize); err != nil {
		return AmoroOptimizerPage{}, err
	}
	group = strings.TrimSpace(group)
	if group == "" {
		group = "all"
	}
	if group != "all" {
		validated, err := validateAmoroGroupName(group)
		if err != nil {
			return AmoroOptimizerPage{}, err
		}
		group = validated
	}
	path := "/optimize/optimizerGroups/" + url.PathEscape(group) + "/optimizers?page=" +
		strconv.Itoa(page) + "&pageSize=" + strconv.Itoa(pageSize)
	pageResult, err := s.fetchAMSPage(ctx, path)
	if err != nil {
		return AmoroOptimizerPage{}, err
	}
	items := make([]AmoroOptimizerInfo, 0, len(pageResult.items))
	for _, rawItem := range pageResult.items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		optimizer := AmoroOptimizerInfo{}
		if value, ok := amoroStringField(item, "groupName", "group"); ok {
			optimizer.Group = value
		} else if group != "all" {
			optimizer.Group = group
		}
		if value, ok := amoroStringField(item, "container"); ok {
			optimizer.Container = value
		}
		if value, ok := amoroIntField(item, "coreNumber", "parallelism", "threadCount"); ok {
			converted := int(value)
			optimizer.Parallelism = &converted
		}
		if value, ok := amoroIntField(item, "memory", "memoryMb"); ok {
			optimizer.MemoryMb = &value
		}
		if value, ok := amoroTimeField(item, "startTime"); ok {
			optimizer.StartTime = value
		}
		if value, ok := amoroTimeField(item, "touchTime"); ok {
			optimizer.TouchTime = value
		}
		if value, ok := amoroStringField(item, "jobId", "resourceId", "resourceID"); ok {
			optimizer.ResourceID = value
		}
		items = append(items, optimizer)
	}
	return AmoroOptimizerPage{Items: items, Total: pageResult.total}, nil
}

func (s *AmoroService) CreateOptimizer(ctx context.Context, optimizerGroup string, parallelism int) error {
	group, err := validateAmoroGroupName(optimizerGroup)
	if err != nil {
		return err
	}
	if group == "all" {
		return errors.New("Amoro 优化组名称无效")
	}
	if parallelism < 1 || parallelism > amoroOptimizerMaxParallelism {
		return errors.New("Amoro 优化器并发度无效")
	}
	payload := map[string]any{
		"optimizerGroup": group,
		"parallelism":    parallelism,
	}
	_, err = s.mutateAMS(ctx, http.MethodPost, "/optimize/optimizers", payload)
	return err
}

// ReleaseOptimizer releases a single optimizer through AMS. It never deletes
// the optimizer group and never issues any request for an invalid resource ID.
func (s *AmoroService) ReleaseOptimizer(ctx context.Context, resourceID string) error {
	resourceID, err := validateAmoroResourceID(resourceID)
	if err != nil {
		return err
	}
	_, err = s.mutateAMS(ctx, http.MethodDelete, "/optimize/optimizers/"+url.PathEscape(resourceID), nil)
	return err
}

func (s *AmoroService) OptimizingProcesses(ctx context.Context, catalog string, database string, table string, page int, pageSize int) (AmoroOptimizingProcessPage, error) {
	if err := validateAmoroPagination(page, pageSize); err != nil {
		return AmoroOptimizingProcessPage{}, err
	}
	var err error
	catalog, err = s.requireConfiguredCatalog(catalog)
	if err != nil {
		return AmoroOptimizingProcessPage{}, err
	}
	database, err = validateAmoroPathSegment("database", database)
	if err != nil {
		return AmoroOptimizingProcessPage{}, err
	}
	table, err = validateAmoroPathSegment("table", table)
	if err != nil {
		return AmoroOptimizingProcessPage{}, err
	}
	path := "/tables/catalogs/" + url.PathEscape(catalog) + "/dbs/" + url.PathEscape(database) +
		"/tables/" + url.PathEscape(table) + "/optimizing-processes?page=" +
		strconv.Itoa(page) + "&pageSize=" + strconv.Itoa(pageSize)
	pageResult, err := s.fetchAMSPage(ctx, path)
	if err != nil {
		return AmoroOptimizingProcessPage{}, err
	}
	items := make([]AmoroOptimizingProcessInfo, 0, len(pageResult.items))
	for _, rawItem := range pageResult.items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		processID, ok := amoroIDField(item, "processId")
		if !ok || processID == "" {
			continue
		}
		process := AmoroOptimizingProcessInfo{ProcessID: processID}
		populateAmoroOptimizingFields(item, &process.OptimizingType, &process.Status, &process.StartTime,
			&process.EndTime, &process.DurationMs, &process.InputFileCount, &process.InputSize,
			&process.OutputFileCount, &process.OutputSize, &process.FailReason)
		items = append(items, process)
	}
	return AmoroOptimizingProcessPage{Items: items, Total: pageResult.total}, nil
}

func (s *AmoroService) OptimizingTasks(ctx context.Context, catalog string, database string, table string, processID string, page int, pageSize int) (AmoroOptimizingTaskPage, error) {
	if err := validateAmoroPagination(page, pageSize); err != nil {
		return AmoroOptimizingTaskPage{}, err
	}
	var err error
	catalog, err = s.requireConfiguredCatalog(catalog)
	if err != nil {
		return AmoroOptimizingTaskPage{}, err
	}
	database, err = validateAmoroPathSegment("database", database)
	if err != nil {
		return AmoroOptimizingTaskPage{}, err
	}
	table, err = validateAmoroPathSegment("table", table)
	if err != nil {
		return AmoroOptimizingTaskPage{}, err
	}
	processID, err = validateAmoroPathSegment("processId", processID)
	if err != nil {
		return AmoroOptimizingTaskPage{}, err
	}
	path := "/tables/catalogs/" + url.PathEscape(catalog) + "/dbs/" + url.PathEscape(database) +
		"/tables/" + url.PathEscape(table) + "/optimizing-processes/" + url.PathEscape(processID) +
		"/tasks?page=" + strconv.Itoa(page) + "&pageSize=" + strconv.Itoa(pageSize)
	pageResult, err := s.fetchAMSPage(ctx, path)
	if err != nil {
		return AmoroOptimizingTaskPage{}, err
	}
	items := make([]AmoroOptimizingTaskInfo, 0, len(pageResult.items))
	for _, rawItem := range pageResult.items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		taskID, ok := amoroIDField(item, "taskId")
		if !ok || taskID == "" {
			continue
		}
		task := AmoroOptimizingTaskInfo{TaskID: taskID}
		populateAmoroOptimizingFields(item, &task.OptimizingType, &task.Status, &task.StartTime,
			&task.EndTime, &task.DurationMs, &task.InputFileCount, &task.InputSize,
			&task.OutputFileCount, &task.OutputSize, &task.FailReason)
		items = append(items, task)
	}
	return AmoroOptimizingTaskPage{Items: items, Total: pageResult.total}, nil
}

func populateAmoroOptimizingFields(
	item map[string]any,
	optimizingType *string,
	status *string,
	startTime *string,
	endTime *string,
	durationMs **int64,
	inputFileCount **int64,
	inputSize **int64,
	outputFileCount **int64,
	outputSize **int64,
	failReason *string,
) {
	if value, ok := amoroStringField(item, "optimizingType", "type"); ok {
		*optimizingType = value
	}
	if value, ok := amoroStringField(item, "status"); ok {
		*status = value
	}
	if value, ok := amoroTimeField(item, "startTime"); ok {
		*startTime = value
	}
	if value, ok := amoroTimeField(item, "endTime", "finishTime"); ok {
		*endTime = value
	}
	if value, ok := amoroIntField(item, "duration", "durationMs", "costTime"); ok {
		*durationMs = &value
	}
	if rawFiles, exists := item["inputFiles"]; exists && rawFiles != nil {
		if files, ok := rawFiles.(map[string]any); ok {
			if value, ok := amoroIntField(files, "fileCnt", "fileCount", "count"); ok {
				*inputFileCount = &value
			}
			if value, ok := amoroIntField(files, "totalSize", "size"); ok {
				*inputSize = &value
			}
		}
	}
	if rawFiles, exists := item["outputFiles"]; exists && rawFiles != nil {
		if files, ok := rawFiles.(map[string]any); ok {
			if value, ok := amoroIntField(files, "fileCnt", "fileCount", "count"); ok {
				*outputFileCount = &value
			}
			if value, ok := amoroIntField(files, "totalSize", "size"); ok {
				*outputSize = &value
			}
		}
	}
	if value, ok := amoroStringField(item, "failReason"); ok {
		*failReason = value
	}
}

type amoroPageResult struct {
	items []any
	total int
}

func (s *AmoroService) fetchAMSPage(ctx context.Context, path string) (amoroPageResult, error) {
	var result any
	if err := s.getAMSResult(ctx, path, &result); err != nil {
		return amoroPageResult{}, err
	}
	page, err := parseAmoroPageResult(result)
	if err != nil {
		return amoroPageResult{}, err
	}
	return page, nil
}

func parseAmoroPageResult(result any) (amoroPageResult, error) {
	if result == nil {
		return amoroPageResult{items: make([]any, 0)}, nil
	}
	switch typed := result.(type) {
	case []any:
		return amoroPageResult{items: typed, total: len(typed)}, nil
	case map[string]any:
		rawList, found := amoroMapFirstValue(typed, "list", "items", "records")
		if !found {
			if data, exists := typed["data"]; exists && data != nil {
				if nested, isMap := data.(map[string]any); isMap {
					if nestedList, nestedFound := amoroMapFirstValue(nested, "list", "items", "records"); nestedFound {
						rawList = nestedList
						found = true
						typed = nested
					}
				} else if nestedList, isList := data.([]any); isList {
					rawList = nestedList
					found = true
				}
			}
		}
		if !found {
			return amoroPageResult{}, errors.New("Amoro 分页响应格式无效")
		}
		items := make([]any, 0)
		if rawList != nil {
			typedItems, ok := rawList.([]any)
			if !ok {
				return amoroPageResult{}, errors.New("Amoro 分页响应格式无效")
			}
			items = typedItems
		}
		page := amoroPageResult{items: items, total: len(items)}
		if total, ok := amoroIntField(typed, "total", "totalCount", "count"); ok {
			page.total = int(total)
		}
		return page, nil
	default:
		return amoroPageResult{}, errors.New("Amoro 分页响应格式无效")
	}
}

func amoroMapFirstValue(item map[string]any, keys ...string) (any, bool) {
	for _, key := range keys {
		if value, exists := item[key]; exists {
			return value, true
		}
	}
	return nil, false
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
		return "", errors.New("请求 Amoro 失败")
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return "", errors.New("读取 Amoro 响应失败")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("Amoro 返回 HTTP %d", response.StatusCode)
	}
	if strings.TrimSpace(string(responseBody)) == "" {
		return "", nil
	}
	var wrapper amsEnvelope
	if err := json.Unmarshal(responseBody, &wrapper); err != nil {
		return "", errors.New("解析 Amoro AMS 响应失败")
	}
	if wrapper.Code != nil && *wrapper.Code != 0 && *wrapper.Code != http.StatusOK {
		return "", errors.New("Amoro AMS 请求失败")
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
		return errors.New("请求 Amoro 失败")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return errors.New("读取 Amoro 响应失败")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Amoro 返回 HTTP %d", response.StatusCode)
	}
	if !envelope {
		if len(strings.TrimSpace(string(body))) == 0 || strings.TrimSpace(string(body)) == "null" {
			return nil
		}
		if err := decodeAmoroJSON(body, target); err != nil {
			return errors.New("解析 Amoro REST 数据失败")
		}
		return nil
	}

	var wrapper amsEnvelope
	if err := json.Unmarshal(body, &wrapper); err == nil && (wrapper.Code != nil || len(wrapper.Result) > 0) {
		if wrapper.Code != nil && *wrapper.Code != 0 && *wrapper.Code != http.StatusOK {
			return errors.New("Amoro AMS 请求失败")
		}
		trimmed := strings.TrimSpace(string(wrapper.Result))
		if trimmed == "" || trimmed == "null" {
			return nil
		}
		if err := decodeAmoroJSON(wrapper.Result, target); err != nil {
			return errors.New("解析 Amoro AMS 数据失败")
		}
		return nil
	}
	if err := decodeAmoroJSON(body, target); err != nil {
		return errors.New("解析 Amoro AMS 响应失败")
	}
	return nil
}

func decodeAmoroJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(target)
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
		Properties:     sanitizeAmoroAnyProperties(properties),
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
				Catalog:  catalog,
				Database: namespace,
				Table:    name,
				Status:   "unknown",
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
		name, ok := amoroStringField(item, "name", "groupName", "resourceGroupName")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		status, _ := amoroStringField(item, "status", "state")
		status = strings.ToLower(strings.TrimSpace(status))
		if status == "" {
			status = "unknown"
		}
		properties := map[string]string{}
		if rawProperties, ok := item["properties"].(map[string]any); ok {
			for key, value := range rawProperties {
				properties[key] = fmt.Sprint(value)
			}
		}
		properties = sanitizeAmoroStringProperties(properties)
		id, _ := amoroStringField(item, "id", "resourceGroupId")
		if id == "" {
			id = "amoro-group-" + name
		}
		group := AmoroGroupInfo{
			ID:         id,
			Name:       name,
			Status:     status,
			Container:  func() string { value, _ := amoroStringField(item, "container"); return value }(),
			Properties: properties,
			TableCount: 0,
		}
		if count, ok := amoroIntField(item, "optimizerCount", "optimizers"); ok {
			converted := int(count)
			group.OptimizerCount = &converted
		} else if count, ok := amoroIntField(item, "count"); ok {
			converted := int(count)
			group.OptimizerCount = &converted
		}
		if count, ok := amoroIntField(item, "tableCount"); ok {
			group.TableCount = int(count)
		}
		if updatedAt, ok := amoroTimeField(item, "updatedAt", "updateTime", "lastModifiedTime"); ok {
			group.UpdatedAt = updatedAt
		}
		result = append(result, group)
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

const amoroMaskedPropertyValue = "******"

func amoroAnyField(item map[string]any, keys ...string) (any, bool) {
	for _, key := range keys {
		value, exists := item[key]
		if exists && value != nil {
			return value, true
		}
	}
	return nil, false
}

func amoroStringField(item map[string]any, keys ...string) (string, bool) {
	for _, key := range keys {
		value, exists := item[key]
		if !exists || value == nil {
			continue
		}
		var text string
		switch typed := value.(type) {
		case string:
			text = strings.TrimSpace(typed)
		case json.Number:
			text = strings.TrimSpace(typed.String())
		case float64:
			text = strconv.FormatFloat(typed, 'f', -1, 64)
		case int:
			text = strconv.Itoa(typed)
		case int64:
			text = strconv.FormatInt(typed, 10)
		case int32:
			text = strconv.FormatInt(int64(typed), 10)
		default:
			continue
		}
		if text != "" && text != "<nil>" && text != "null" {
			return text, true
		}
	}
	return "", false
}

func amoroIDField(item map[string]any, keys ...string) (string, bool) {
	for _, key := range keys {
		value, exists := item[key]
		if !exists || value == nil {
			continue
		}
		switch typed := value.(type) {
		case string:
			if text := strings.TrimSpace(typed); text != "" && text != "null" {
				return text, true
			}
		case json.Number:
			if text := strings.TrimSpace(typed.String()); text != "" {
				return text, true
			}
		case float64:
			if math.IsNaN(typed) || math.IsInf(typed, 0) {
				continue
			}
			if typed == math.Trunc(typed) && math.Abs(typed) < 9e15 {
				return strconv.FormatInt(int64(typed), 10), true
			}
			return strconv.FormatFloat(typed, 'f', -1, 64), true
		case int:
			return strconv.Itoa(typed), true
		case int64:
			return strconv.FormatInt(typed, 10), true
		case int32:
			return strconv.FormatInt(int64(typed), 10), true
		}
	}
	return "", false
}

func amoroIntField(item map[string]any, keys ...string) (int64, bool) {
	for _, key := range keys {
		value, exists := item[key]
		if !exists || value == nil {
			continue
		}
		switch typed := value.(type) {
		case json.Number:
			if parsed, err := typed.Int64(); err == nil {
				return parsed, true
			}
			if parsed, err := typed.Float64(); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) && parsed == math.Trunc(parsed) {
				return int64(parsed), true
			}
		case float64:
			if !math.IsNaN(typed) && !math.IsInf(typed, 0) && typed == math.Trunc(typed) {
				return int64(typed), true
			}
		case float32:
			value := float64(typed)
			if !math.IsNaN(value) && !math.IsInf(value, 0) && value == math.Trunc(value) {
				return int64(value), true
			}
		case int:
			return int64(typed), true
		case int64:
			return typed, true
		case int32:
			return int64(typed), true
		case string:
			text := strings.TrimSpace(typed)
			if text == "" {
				continue
			}
			if parsed, err := strconv.ParseInt(text, 10, 64); err == nil {
				return parsed, true
			}
			if parsed, err := strconv.ParseFloat(text, 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) && parsed == math.Trunc(parsed) {
				return int64(parsed), true
			}
		}
	}
	return 0, false
}

func amoroTimeField(item map[string]any, keys ...string) (string, bool) {
	for _, key := range keys {
		value, exists := item[key]
		if !exists || value == nil {
			continue
		}
		switch typed := value.(type) {
		case json.Number:
			if formatted, ok := amoroFormatEpochMillisString(typed.String()); ok {
				return formatted, true
			}
		case float64:
			if math.IsNaN(typed) || math.IsInf(typed, 0) {
				continue
			}
			if formatted, ok := amoroFormatEpochMillis(int64(typed)); ok {
				return formatted, true
			}
		case int:
			if formatted, ok := amoroFormatEpochMillis(int64(typed)); ok {
				return formatted, true
			}
		case int64:
			if formatted, ok := amoroFormatEpochMillis(typed); ok {
				return formatted, true
			}
		case int32:
			if formatted, ok := amoroFormatEpochMillis(int64(typed)); ok {
				return formatted, true
			}
		case string:
			text := strings.TrimSpace(typed)
			if text == "" || text == "null" {
				continue
			}
			if formatted, ok := amoroNormalizeTimeString(text); ok {
				return formatted, true
			}
		}
	}
	return "", false
}

func amoroFormatEpochMillis(value int64) (string, bool) {
	if value <= 0 {
		return "", false
	}
	var instant time.Time
	switch {
	case value >= 100000000000:
		instant = time.UnixMilli(value)
	case value >= 100000000:
		instant = time.Unix(value, 0)
	default:
		return "", false
	}
	return instant.UTC().Format(time.RFC3339Nano), true
}

func amoroFormatEpochMillisString(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return amoroFormatEpochMillis(parsed)
	}
	if parsed, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) && parsed == math.Trunc(parsed) {
		return amoroFormatEpochMillis(int64(parsed))
	}
	return amoroNormalizeTimeString(raw)
}

func amoroNormalizeTimeString(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return "", false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UTC().Format(time.RFC3339Nano), true
		}
	}
	return raw, true
}

func amoroSensitivePropertyKey(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	for _, marker := range []string{
		"password", "passwd", "secret", "token", "credential",
		"access-key", "accesskey", "secret-key", "private-key", "api-key", "apikey",
		"authorization", "keytab",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return strings.HasSuffix(normalized, "-key") || strings.HasSuffix(normalized, ".key")
}

func sanitizeAmoroAnyProperties(properties map[string]any) map[string]any {
	if properties == nil {
		return nil
	}
	result := make(map[string]any, len(properties))
	for key, value := range properties {
		if amoroSensitivePropertyKey(key) {
			if value == nil || fmt.Sprint(value) == "" {
				result[key] = value
			} else {
				result[key] = amoroMaskedPropertyValue
			}
			continue
		}
		result[key] = sanitizeAmoroAnyValue(value)
	}
	return result
}

func sanitizeAmoroAnyValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return sanitizeAmoroAnyProperties(typed)
	case []any:
		result := make([]any, len(typed))
		for i, item := range typed {
			result[i] = sanitizeAmoroAnyValue(item)
		}
		return result
	default:
		return value
	}
}

func sanitizeAmoroStringProperties(properties map[string]string) map[string]string {
	if properties == nil {
		return map[string]string{}
	}
	result := make(map[string]string, len(properties))
	for key, value := range properties {
		if amoroSensitivePropertyKey(key) && value != "" {
			result[key] = amoroMaskedPropertyValue
			continue
		}
		result[key] = value
	}
	return result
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
