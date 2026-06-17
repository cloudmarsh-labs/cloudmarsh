package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
)

const (
	maxAuditRequestBodyBytes = 64 * 1024
	maxAuditResponseBytes    = 4 * 1024
)

func captureAuditRequestJSON(contentType string, contentLength int64, body io.ReadCloser) (string, io.ReadCloser) {
	if body == nil {
		return jsonObject(map[string]any{}), body
	}

	lowerContentType := strings.ToLower(contentType)
	if strings.Contains(lowerContentType, "multipart/form-data") {
		return jsonObject(map[string]any{
			"contentType":   contentType,
			"contentLength": contentLength,
			"omitted":       "multipart file content omitted",
		}), body
	}
	if contentLength < 0 || contentLength > maxAuditRequestBodyBytes {
		return jsonObject(map[string]any{
			"contentType":   contentType,
			"contentLength": contentLength,
			"omitted":       "request body omitted",
		}), body
	}

	raw, err := io.ReadAll(body)
	if err != nil {
		return jsonObject(map[string]any{
			"contentType": contentType,
			"error":       "read request body failed",
		}), body
	}
	restored := io.NopCloser(bytes.NewReader(raw))
	if len(bytes.TrimSpace(raw)) == 0 {
		return jsonObject(map[string]any{}), restored
	}

	switch {
	case strings.Contains(lowerContentType, "application/json"):
		var payload any
		if err := json.Unmarshal(raw, &payload); err != nil {
			return jsonObject(map[string]any{
				"contentType": contentType,
				"bytes":       len(raw),
				"omitted":     "invalid json body omitted",
			}), restored
		}
		return jsonObject(redactAuditValue(payload)), restored
	case strings.Contains(lowerContentType, "application/x-www-form-urlencoded"):
		values, err := url.ParseQuery(string(raw))
		if err != nil {
			return jsonObject(map[string]any{
				"contentType": contentType,
				"bytes":       len(raw),
				"omitted":     "invalid form body omitted",
			}), restored
		}
		return jsonObject(redactAuditValue(valuesToMap(values))), restored
	default:
		return jsonObject(map[string]any{
			"contentType": contentType,
			"bytes":       len(raw),
			"omitted":     "unsupported body content omitted",
		}), restored
	}
}

func auditQueryJSON(values url.Values) string {
	if len(values) == 0 {
		return jsonObject(map[string]any{})
	}
	return jsonObject(redactAuditValue(valuesToMap(values)))
}

func extractAuditError(status int, responseBody string) string {
	if status < 400 {
		return ""
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(responseBody), &payload); err == nil {
		if value, ok := payload["error"].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
		if value, ok := payload["message"].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	if trimmed := strings.TrimSpace(responseBody); trimmed != "" {
		if len(trimmed) > maxAuditResponseBytes {
			trimmed = trimmed[:maxAuditResponseBytes]
		}
		return trimmed
	}
	return fmt.Sprintf("HTTP %d", status)
}

func valuesToMap(values url.Values) map[string]any {
	result := make(map[string]any, len(values))
	for key, list := range values {
		if len(list) == 1 {
			result[key] = list[0]
			continue
		}
		copied := make([]string, len(list))
		copy(copied, list)
		result[key] = copied
	}
	return result
}

func redactAuditValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, nested := range typed {
			if isSensitiveAuditKey(key) {
				result[key] = "***"
				continue
			}
			result[key] = redactAuditValue(nested)
		}
		return result
	case map[string][]string:
		result := make(map[string]any, len(typed))
		for key, nested := range typed {
			if isSensitiveAuditKey(key) {
				result[key] = "***"
				continue
			}
			values := make([]string, len(nested))
			copy(values, nested)
			result[key] = values
		}
		return result
	case []any:
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			result = append(result, redactAuditValue(item))
		}
		return result
	default:
		return value
	}
}

func isSensitiveAuditKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(key), "-", "_"))
	sensitiveParts := []string{
		"password",
		"passwd",
		"pwd",
		"token",
		"secret",
		"authorization",
		"access_key",
		"accesskey",
		"secret_key",
		"secretkey",
		"api_key",
		"apikey",
	}
	for _, part := range sensitiveParts {
		if strings.Contains(normalized, part) {
			return true
		}
	}
	return false
}

func jsonObject(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(raw)
}
