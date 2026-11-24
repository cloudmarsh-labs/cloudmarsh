package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/config"
)

const (
	lakehouseFlinkCatalogName = "lakehouse"
	icebergNamespaceJoiner    = "\x1f"
)

type icebergRESTCatalogClient struct {
	baseURL   string
	prefix    string
	username  string
	password  string
	http      *http.Client
	pageSize  string
	ctx       context.Context
	ctxCancel context.CancelFunc
}

func newIcebergRESTCatalogClient(cfg config.Config) (*icebergRESTCatalogClient, error) {
	baseURL := normalizeIcebergRESTBaseURL(cfg.AmoroRestURI)
	if baseURL == "" {
		return nil, errors.New("未配置 AMORO_REST_URI，无法加载湖仓表元数据")
	}
	prefix := strings.Trim(strings.TrimSpace(cfg.AmoroWarehouse), "/")
	if prefix == "" {
		return nil, errors.New("未配置 AMORO_WAREHOUSE，无法加载湖仓表元数据")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	return &icebergRESTCatalogClient{
		baseURL:   baseURL,
		prefix:    prefix,
		username:  strings.TrimSpace(cfg.AmoroUsername),
		password:  cfg.AmoroPassword,
		http:      &http.Client{Timeout: 12 * time.Second},
		pageSize:  "1000",
		ctx:       ctx,
		ctxCancel: cancel,
	}, nil
}

func (c *icebergRESTCatalogClient) ListTables() ([]LakehouseCatalogTable, error) {
	defer c.ctxCancel()
	if configuredPrefix, err := c.loadConfiguredPrefix(); err == nil && configuredPrefix != "" {
		c.prefix = configuredPrefix
	}

	var firstErr error
	gotEmptyResult := false
	for _, prefix := range catalogPrefixCandidates(c.prefix) {
		c.prefix = prefix
		tables, err := c.listTablesWithCurrentPrefix()
		if err == nil && len(tables) > 0 {
			return tables, nil
		}
		if err == nil {
			gotEmptyResult = true
			continue
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		if gotEmptyResult {
			return []LakehouseCatalogTable{}, nil
		}
		return nil, firstErr
	}
	return []LakehouseCatalogTable{}, nil
}

func (c *icebergRESTCatalogClient) listTablesWithCurrentPrefix() ([]LakehouseCatalogTable, error) {
	namespaces, err := c.listAllNamespaces()
	if err != nil {
		return nil, err
	}

	tables := make([]LakehouseCatalogTable, 0)
	for _, namespace := range namespaces {
		namespaceTables, err := c.listTablesInNamespace(namespace)
		if err != nil {
			return nil, err
		}
		tables = append(tables, namespaceTables...)
	}
	return tables, nil
}

func (c *icebergRESTCatalogClient) loadConfiguredPrefix() (string, error) {
	values := url.Values{}
	values.Set("warehouse", c.prefix)
	body, err := c.getJSON("config", values)
	if err != nil {
		return "", err
	}
	defaults, _ := body["defaults"].(map[string]any)
	overrides, _ := body["overrides"].(map[string]any)
	if value := stringMapValue(overrides, "prefix"); value != "" {
		return strings.Trim(value, "/"), nil
	}
	if value := stringMapValue(defaults, "prefix"); value != "" {
		return strings.Trim(value, "/"), nil
	}
	return "", nil
}

func (c *icebergRESTCatalogClient) listAllNamespaces() ([][]string, error) {
	seen := map[string]struct{}{}
	result := make([][]string, 0)
	queue := [][]string{{}}

	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]

		children, err := c.listNamespaces(parent)
		if err != nil {
			if len(parent) > 0 && isIcebergNotFound(err) {
				continue
			}
			return nil, err
		}
		for _, namespace := range children {
			key := namespaceKey(namespace)
			if key == "" {
				continue
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			result = append(result, namespace)
			queue = append(queue, namespace)
		}
	}
	return result, nil
}

func (c *icebergRESTCatalogClient) listNamespaces(parent []string) ([][]string, error) {
	values := url.Values{}
	values.Set("page-size", c.pageSize)
	if len(parent) > 0 {
		values.Set("parent", strings.Join(parent, icebergNamespaceJoiner))
	}

	result := make([][]string, 0)
	for {
		body, err := c.getJSON(c.catalogPath("namespaces"), values)
		if err != nil {
			return nil, err
		}
		result = append(result, parseIcebergNamespaces(body)...)
		token := pageToken(body)
		if token == "" {
			break
		}
		values.Set("page-token", token)
	}
	return result, nil
}

func (c *icebergRESTCatalogClient) listTablesInNamespace(namespace []string) ([]LakehouseCatalogTable, error) {
	values := url.Values{}
	values.Set("page-size", c.pageSize)
	path := c.catalogPath("namespaces", encodeIcebergNamespace(namespace), "tables")

	result := make([]LakehouseCatalogTable, 0)
	for {
		body, err := c.getJSON(path, values)
		if err != nil {
			if isIcebergNotFound(err) {
				return result, nil
			}
			return nil, err
		}
		for _, table := range parseIcebergTables(body, namespace) {
			if table.Database == "" {
				table.Database = strings.Join(namespace, ".")
			}
			table.Catalog = lakehouseFlinkCatalogName
			result = append(result, table)
		}
		token := pageToken(body)
		if token == "" {
			break
		}
		values.Set("page-token", token)
	}
	return result, nil
}

func (c *icebergRESTCatalogClient) getJSON(path string, values url.Values) (map[string]any, error) {
	requestURL := c.endpoint(path, values)
	request, err := http.NewRequestWithContext(c.ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	if c.username != "" || c.password != "" {
		request.SetBasicAuth(c.username, c.password)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, icebergRESTError{
			statusCode: response.StatusCode,
			message:    readShortBody(response.Body),
		}
	}

	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body, nil
}

func (c *icebergRESTCatalogClient) endpoint(path string, values url.Values) string {
	requestURL := c.baseURL + "/" + strings.TrimLeft(path, "/")
	if len(values) > 0 {
		requestURL += "?" + values.Encode()
	}
	return requestURL
}

func (c *icebergRESTCatalogClient) catalogPath(parts ...string) string {
	all := make([]string, 0, len(parts)+1)
	all = append(all, escapePathSegments(c.prefix)...)
	for _, part := range parts {
		if part == "" {
			continue
		}
		all = append(all, strings.Trim(part, "/"))
	}
	return strings.Join(all, "/")
}

func catalogPrefixCandidates(prefix string) []string {
	seen := map[string]struct{}{}
	candidates := make([]string, 0, 3)
	trimmed := strings.Trim(prefix, "/")
	configured := []string{trimmed}
	// Amoro releases and deployment modes have used both `/v1/<catalog>/...`
	// and `/v1/catalogs/<catalog>/...` as the REST catalog prefix. The
	// `/v1/config` endpoint is optional, so keep the alternate form as a
	// compatibility candidate when it is not already present.
	if trimmed != "" && !strings.HasPrefix(trimmed, "catalogs/") {
		configured = append(configured, "catalogs/"+trimmed)
	}
	configured = append(configured, "")
	for _, candidate := range configured {
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		candidates = append(candidates, candidate)
	}
	return candidates
}

type icebergRESTError struct {
	statusCode int
	message    string
}

func (e icebergRESTError) Error() string {
	if strings.TrimSpace(e.message) == "" {
		return fmt.Sprintf("湖仓 catalog 请求失败，HTTP %d", e.statusCode)
	}
	return fmt.Sprintf("湖仓 catalog 请求失败，HTTP %d：%s", e.statusCode, e.message)
}

func isIcebergNotFound(err error) bool {
	var restErr icebergRESTError
	return errors.As(err, &restErr) && restErr.statusCode == http.StatusNotFound
}

func normalizeIcebergRESTBaseURL(value string) string {
	baseURL := strings.TrimRight(strings.TrimSpace(value), "/")
	if baseURL == "" {
		return ""
	}
	if strings.HasSuffix(baseURL, "/v1") {
		return baseURL
	}
	return baseURL + "/v1"
}

func parseIcebergNamespaces(body map[string]any) [][]string {
	value, ok := firstMapValue(body, "namespaces", "items", "data")
	if !ok {
		return nil
	}
	rows, ok := value.([]any)
	if !ok {
		return nil
	}

	result := make([][]string, 0, len(rows))
	for _, row := range rows {
		namespace := parseIcebergNamespaceValue(row)
		if len(namespace) > 0 {
			result = append(result, namespace)
		}
	}
	return result
}

func parseIcebergTables(body map[string]any, fallbackNamespace []string) []LakehouseCatalogTable {
	value, ok := firstMapValue(body, "identifiers", "tables", "items", "data")
	if !ok {
		return nil
	}
	rows, ok := value.([]any)
	if !ok {
		return nil
	}

	result := make([]LakehouseCatalogTable, 0, len(rows))
	for _, row := range rows {
		table := parseIcebergTableValue(row, fallbackNamespace)
		if table.Table != "" {
			result = append(result, table)
		}
	}
	return result
}

func parseIcebergTableValue(value any, fallbackNamespace []string) LakehouseCatalogTable {
	switch typed := value.(type) {
	case string:
		return LakehouseCatalogTable{
			Database: strings.Join(fallbackNamespace, "."),
			Table:    strings.TrimSpace(typed),
		}
	case map[string]any:
		if nested, ok := typed["identifier"]; ok {
			return parseIcebergTableValue(nested, fallbackNamespace)
		}
		if nested, ok := typed["tableIdentifier"]; ok {
			return parseIcebergTableValue(nested, fallbackNamespace)
		}
		namespace := parseIcebergNamespaceValue(typed["namespace"])
		if len(namespace) == 0 {
			namespace = fallbackNamespace
		}
		name := stringMapValue(typed, "name")
		if name == "" {
			name = stringMapValue(typed, "table")
		}
		if name == "" {
			name = stringMapValue(typed, "tableName")
		}
		return LakehouseCatalogTable{
			Database: strings.Join(namespace, "."),
			Table:    strings.TrimSpace(name),
		}
	default:
		return LakehouseCatalogTable{}
	}
}

func parseIcebergNamespaceValue(value any) []string {
	switch typed := value.(type) {
	case string:
		return splitNamespaceString(typed)
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			part := strings.TrimSpace(fmt.Sprint(item))
			if part != "" {
				result = append(result, part)
			}
		}
		return result
	case map[string]any:
		if nested, ok := typed["namespace"]; ok {
			return parseIcebergNamespaceValue(nested)
		}
		if name := stringMapValue(typed, "name"); name != "" {
			return splitNamespaceString(name)
		}
		if name := stringMapValue(typed, "database"); name != "" {
			return splitNamespaceString(name)
		}
	default:
		return nil
	}
	return nil
}

func splitNamespaceString(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if strings.Contains(value, icebergNamespaceJoiner) {
		return splitNonEmpty(value, icebergNamespaceJoiner)
	}
	return splitNonEmpty(value, ".")
}

func splitNonEmpty(value string, separator string) []string {
	parts := strings.Split(value, separator)
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func encodeIcebergNamespace(namespace []string) string {
	return url.PathEscape(strings.Join(namespace, icebergNamespaceJoiner))
}

func escapePathSegments(value string) []string {
	segments := splitNonEmpty(value, "/")
	result := make([]string, 0, len(segments))
	for _, segment := range segments {
		result = append(result, url.PathEscape(segment))
	}
	return result
}

func namespaceKey(namespace []string) string {
	parts := make([]string, 0, len(namespace))
	for _, part := range namespace {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, strings.ToLower(part))
		}
	}
	return strings.Join(parts, icebergNamespaceJoiner)
}

func firstMapValue(body map[string]any, keys ...string) (any, bool) {
	for _, key := range keys {
		if value, ok := body[key]; ok {
			return value, true
		}
	}
	return nil, false
}

func stringMapValue(body map[string]any, keys ...string) string {
	for _, key := range keys {
		value, ok := body[key]
		if !ok || value == nil {
			continue
		}
		if text := strings.TrimSpace(fmt.Sprint(value)); text != "" && text != "<nil>" {
			return text
		}
	}
	return ""
}

func pageToken(body map[string]any) string {
	return stringMapValue(body, "next-page-token", "nextPageToken", "next_page_token")
}

func readShortBody(reader io.Reader) string {
	bytes, err := io.ReadAll(io.LimitReader(reader, 2048))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(bytes))
}
