package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

type LakehouseSnapshot struct {
	ID           string
	ParentID     string
	ManifestList string
	Operation    string
	Timestamp    *time.Time
}

func tableMetadataBody(body map[string]any) map[string]any {
	if metadata, ok := body["metadata"].(map[string]any); ok && len(metadata) > 0 {
		return metadata
	}
	if metadata, ok := body["tableMetadata"].(map[string]any); ok && len(metadata) > 0 {
		return metadata
	}
	return body
}

func currentIcebergSchema(metadata map[string]any) map[string]any {
	schemas := mapSlice(metadata["schemas"])
	if len(schemas) == 0 {
		if schema, ok := metadata["schema"].(map[string]any); ok {
			return schema
		}
		return nil
	}
	currentID := intValue(metadata["current-schema-id"])
	if currentID != 0 {
		for _, schema := range schemas {
			if intValue(schema["schema-id"]) == currentID {
				return schema
			}
		}
	}
	return schemas[len(schemas)-1]
}

func currentIcebergPartitionSpec(metadata map[string]any) map[string]any {
	specs := mapSlice(metadata["partition-specs"])
	if len(specs) > 0 {
		defaultID := intValue(metadata["default-spec-id"])
		if defaultID != 0 {
			for _, spec := range specs {
				if intValue(spec["spec-id"]) == defaultID {
					return spec
				}
			}
		}
		return specs[len(specs)-1]
	}
	if legacy := mapSlice(metadata["partition-spec"]); len(legacy) > 0 {
		return map[string]any{
			"spec-id": metadata["default-spec-id"],
			"fields":  legacy,
		}
	}
	return nil
}

func icebergColumns(metadata map[string]any) []domain.SourceColumn {
	schema := currentIcebergSchema(metadata)
	if schema == nil {
		return nil
	}
	fields := mapSlice(schema["fields"])
	if len(fields) == 0 {
		return nil
	}
	identifierIDs := icebergIdentifierFieldIDs(schema, metadata)
	columns := make([]domain.SourceColumn, 0, len(fields))
	for _, field := range fields {
		name := strings.TrimSpace(stringMapValue(field, "name"))
		if name == "" {
			continue
		}
		columns = append(columns, domain.SourceColumn{
			Name:         name,
			DataType:     icebergTypeString(field["type"]),
			Nullable:     !boolValue(field["required"]),
			IsPrimaryKey: identifierIDs[intValue(field["id"])],
		})
	}
	return columns
}

func icebergIdentifierFieldIDs(schema map[string]any, metadata map[string]any) map[int]bool {
	result := make(map[int]bool)
	appendIDs := func(value any) {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				if id := intValue(item); id != 0 {
					result[id] = true
				}
			}
		case []int:
			for _, item := range typed {
				if item != 0 {
					result[item] = true
				}
			}
		}
	}
	appendIDs(schema["identifier-field-ids"])
	appendIDs(metadata["identifier-field-ids"])
	return result
}

func icebergFieldNamesByID(metadata map[string]any) map[int]string {
	schema := currentIcebergSchema(metadata)
	if schema == nil {
		return map[int]string{}
	}
	result := make(map[int]string)
	for _, field := range mapSlice(schema["fields"]) {
		id := intValue(field["id"])
		name := strings.TrimSpace(stringMapValue(field, "name"))
		if id == 0 || name == "" {
			continue
		}
		result[id] = name
	}
	return result
}

func icebergTypeString(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		typeName := strings.TrimSpace(stringMapValue(typed, "type"))
		if typeName == "" {
			return ""
		}
		if typeName != "list" && typeName != "map" && typeName != "struct" {
			return typeName
		}
		return typeName
	default:
		return strings.TrimSpace(numberString(value))
	}
}

func currentIcebergSnapshot(metadata map[string]any) map[string]any {
	snapshots := mapSlice(metadata["snapshots"])
	if len(snapshots) == 0 {
		return nil
	}
	currentID := numberString(metadata["current-snapshot-id"])
	if currentID == "" {
		if refs, ok := metadata["refs"].(map[string]any); ok {
			if mainRef, ok := refs["main"].(map[string]any); ok {
				currentID = numberString(mainRef["snapshot-id"])
			}
		}
	}
	if currentID != "" {
		for _, snapshot := range snapshots {
			if numberString(snapshot["snapshot-id"]) == currentID {
				return snapshot
			}
		}
	}
	return snapshots[len(snapshots)-1]
}

func icebergSnapshots(metadata map[string]any) []LakehouseSnapshot {
	rows := mapSlice(metadata["snapshots"])
	if len(rows) == 0 {
		return nil
	}
	result := make([]LakehouseSnapshot, 0, len(rows))
	for _, row := range rows {
		id := numberString(row["snapshot-id"])
		if id == "" {
			continue
		}
		operation := strings.TrimSpace(stringMapValue(row, "operation"))
		if operation == "" {
			if summary, ok := row["summary"].(map[string]any); ok {
				operation = strings.TrimSpace(stringMapValue(summary, "operation"))
			}
		}
		result = append(result, LakehouseSnapshot{
			ID:           id,
			ParentID:     numberString(row["parent-snapshot-id"]),
			ManifestList: strings.TrimSpace(stringMapValue(row, "manifest-list", "manifest_list")),
			Operation:    operation,
			Timestamp:    snapshotTimestamp(row),
		})
	}
	return result
}

func (c *icebergRESTCatalogClient) getJSONWithNumbers(path string, values url.Values) (map[string]any, error) {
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
			message:    strings.TrimSpace(readAllAsString(response.Body)),
		}
	}

	decoder := json.NewDecoder(response.Body)
	decoder.UseNumber()
	var body map[string]any
	if err := decoder.Decode(&body); err != nil {
		return nil, err
	}
	return body, nil
}

func (c *icebergRESTCatalogClient) loadTableBodyWithCurrentPrefix(namespace []string, table string) (map[string]any, map[string]any, error) {
	path := c.catalogPath("namespaces", encodeIcebergNamespace(namespace), "tables", url.PathEscape(strings.TrimSpace(table)))
	body, err := c.getJSONWithNumbers(path, nil)
	if err != nil {
		return nil, nil, err
	}
	return body, tableMetadataBody(body), nil
}

func snapshotSummaryValue(metadata map[string]any, keys ...string) string {
	current := currentIcebergSnapshot(metadata)
	if current == nil {
		return ""
	}
	summary, ok := current["summary"].(map[string]any)
	if !ok {
		return ""
	}
	return stringMapValue(summary, keys...)
}

func snapshotTimestamp(snapshot map[string]any) *time.Time {
	millis := coerceInt64(snapshot["timestamp-ms"])
	if millis == 0 {
		millis = coerceInt64(snapshot["timestamp_ms"])
	}
	if millis == 0 {
		return nil
	}
	value := time.UnixMilli(millis).UTC()
	return &value
}

func mapSlice(value any) []map[string]any {
	switch typed := value.(type) {
	case []map[string]any:
		return typed
	case []any:
		result := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if mapped, ok := item.(map[string]any); ok {
				result = append(result, mapped)
			}
		}
		return result
	default:
		return nil
	}
}

func numberString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case int:
		return strconv.Itoa(typed)
	case int8:
		return strconv.FormatInt(int64(typed), 10)
	case int16:
		return strconv.FormatInt(int64(typed), 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case int64:
		return strconv.FormatInt(typed, 10)
	case uint:
		return strconv.FormatUint(uint64(typed), 10)
	case uint8:
		return strconv.FormatUint(uint64(typed), 10)
	case uint16:
		return strconv.FormatUint(uint64(typed), 10)
	case uint32:
		return strconv.FormatUint(uint64(typed), 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	case float32:
		return strconv.FormatInt(int64(typed), 10)
	case float64:
		return strconv.FormatInt(int64(typed), 10)
	default:
		return strings.TrimSpace("")
	}
}

func intValue(value any) int {
	return int(coerceInt64(value))
}

func boolValue(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(typed))
		return err == nil && parsed
	default:
		return false
	}
}

func coerceInt64(value any) int64 {
	switch typed := value.(type) {
	case nil:
		return 0
	case int:
		return int64(typed)
	case int8:
		return int64(typed)
	case int16:
		return int64(typed)
	case int32:
		return int64(typed)
	case int64:
		return typed
	case uint:
		return int64(typed)
	case uint8:
		return int64(typed)
	case uint16:
		return int64(typed)
	case uint32:
		return int64(typed)
	case uint64:
		if typed > uint64(^uint64(0)>>1) {
			return 0
		}
		return int64(typed)
	case float32:
		return int64(typed)
	case float64:
		return int64(typed)
	case json.Number:
		if integer, err := typed.Int64(); err == nil {
			return integer
		}
		if decimal, err := typed.Float64(); err == nil {
			return int64(decimal)
		}
		return 0
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return 0
		}
		if integer, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return integer
		}
		if decimal, err := strconv.ParseFloat(trimmed, 64); err == nil {
			return int64(decimal)
		}
		return 0
	default:
		return 0
	}
}

func readAllAsString(body io.Reader) string {
	bytes, err := io.ReadAll(body)
	if err != nil {
		return ""
	}
	return string(bytes)
}
