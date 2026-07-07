package service

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

type clickHouseConnectionOptions struct {
	raw             map[string]string
	jdbcParams      map[string]string
	dialTimeout     time.Duration
	readTimeout     time.Duration
	hasDialTimeout  bool
	hasReadTimeout  bool
	normalizedInput string
}

func clickHouseTimeoutsForSource(source domain.SourceInstance, defaultDialTimeout, defaultReadTimeout time.Duration) (time.Duration, time.Duration, error) {
	dialTimeout := defaultDialTimeout
	readTimeout := defaultReadTimeout
	if source.Type != domain.SourceTypeClickHouse {
		return dialTimeout, readTimeout, nil
	}
	options, err := parseClickHouseConnectionOptions(source.ConnectionOptions)
	if err != nil {
		return dialTimeout, readTimeout, err
	}
	if options.hasDialTimeout {
		dialTimeout = options.dialTimeout
	}
	if options.hasReadTimeout {
		readTimeout = options.readTimeout
	}
	return dialTimeout, readTimeout, nil
}

func parseClickHouseConnectionOptions(raw string) (clickHouseConnectionOptions, error) {
	options := clickHouseConnectionOptions{
		raw:        map[string]string{},
		jdbcParams: map[string]string{},
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return options, nil
	}

	for _, part := range splitClickHouseConnectionOptionParts(raw) {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			return options, fmt.Errorf("ClickHouse 连接参数 %q 格式错误，请使用 key=value", part)
		}
		key = normalizeClickHouseConnectionOptionKey(key)
		value = strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if !isSupportedClickHouseConnectionOption(key) {
			return options, fmt.Errorf("ClickHouse 连接参数 %q 暂不支持", key)
		}
		options.raw[key] = value
	}

	if value, ok := firstClickHouseOptionValue(options.raw, "connection_timeout", "dial_timeout"); ok {
		duration, err := parseClickHouseTimeoutDuration(value)
		if err != nil {
			return options, fmt.Errorf("ClickHouse connection_timeout 参数无效: %w", err)
		}
		options.dialTimeout = duration
		options.hasDialTimeout = true
	}
	if value, ok := firstClickHouseOptionValue(options.raw, "socket_timeout", "read_timeout"); ok {
		duration, err := parseClickHouseTimeoutDuration(value)
		if err != nil {
			return options, fmt.Errorf("ClickHouse socket_timeout 参数无效: %w", err)
		}
		options.readTimeout = duration
		options.hasReadTimeout = true
	}

	if value, ok := options.raw["connection_timeout"]; ok {
		timeout, err := normalizeClickHouseJDBCTimeoutMillis(value)
		if err != nil {
			return options, fmt.Errorf("ClickHouse connection_timeout 参数无效: %w", err)
		}
		options.jdbcParams["connection_timeout"] = timeout
	} else if value, ok := options.raw["dial_timeout"]; ok {
		timeout, err := normalizeClickHouseJDBCTimeoutMillis(value)
		if err != nil {
			return options, fmt.Errorf("ClickHouse dial_timeout 参数无效: %w", err)
		}
		options.jdbcParams["connection_timeout"] = timeout
	}
	if value, ok := options.raw["socket_timeout"]; ok {
		timeout, err := normalizeClickHouseJDBCTimeoutMillis(value)
		if err != nil {
			return options, fmt.Errorf("ClickHouse socket_timeout 参数无效: %w", err)
		}
		options.jdbcParams["socket_timeout"] = timeout
	} else if value, ok := options.raw["read_timeout"]; ok {
		timeout, err := normalizeClickHouseJDBCTimeoutMillis(value)
		if err != nil {
			return options, fmt.Errorf("ClickHouse read_timeout 参数无效: %w", err)
		}
		options.jdbcParams["socket_timeout"] = timeout
	}
	if value, ok := options.raw["socket_keepalive"]; ok {
		normalized, err := normalizeClickHouseBool(value)
		if err != nil {
			return options, fmt.Errorf("ClickHouse socket_keepalive 参数无效: %w", err)
		}
		options.jdbcParams["socket_keepalive"] = normalized
	}

	options.normalizedInput = formatClickHouseConnectionOptions(options.raw)
	return options, nil
}

func splitClickHouseConnectionOptionParts(raw string) []string {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "?"))
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '&' || r == '\n' || r == '\r' || r == ';'
	})
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field != "" {
			parts = append(parts, field)
		}
	}
	return parts
}

func normalizeClickHouseConnectionOptionKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	key = strings.ReplaceAll(key, "-", "_")
	return key
}

func isSupportedClickHouseConnectionOption(key string) bool {
	switch key {
	case "connection_timeout", "socket_timeout", "dial_timeout", "read_timeout", "socket_keepalive":
		return true
	default:
		return false
	}
}

func firstClickHouseOptionValue(options map[string]string, keys ...string) (string, bool) {
	for _, key := range keys {
		if value, ok := options[key]; ok {
			return value, true
		}
	}
	return "", false
}

func parseClickHouseTimeoutDuration(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, fmt.Errorf("不能为空")
	}
	if isUnsignedInteger(value) {
		millis, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return 0, err
		}
		if millis <= 0 {
			return 0, fmt.Errorf("必须大于 0")
		}
		return time.Duration(millis) * time.Millisecond, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, err
	}
	if duration <= 0 {
		return 0, fmt.Errorf("必须大于 0")
	}
	return duration, nil
}

func normalizeClickHouseJDBCTimeoutMillis(value string) (string, error) {
	value = strings.TrimSpace(value)
	if isUnsignedInteger(value) {
		if _, err := parseClickHouseTimeoutDuration(value); err != nil {
			return "", err
		}
		return value, nil
	}
	duration, err := parseClickHouseTimeoutDuration(value)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(duration.Milliseconds(), 10), nil
}

func normalizeClickHouseBool(value string) (string, error) {
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	if parsed {
		return "true", nil
	}
	return "false", nil
}

func isUnsignedInteger(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func appendClickHouseJDBCParams(jdbcURL string, params map[string]string) string {
	if len(params) == 0 {
		return jdbcURL
	}
	base, rawQuery, _ := strings.Cut(jdbcURL, "?")
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		query = url.Values{}
	}
	for key, value := range params {
		if strings.TrimSpace(value) == "" {
			continue
		}
		query.Set(key, value)
	}
	encoded := query.Encode()
	if encoded == "" {
		return base
	}
	return base + "?" + encoded
}

func formatClickHouseConnectionOptions(options map[string]string) string {
	if len(options) == 0 {
		return ""
	}
	keys := []string{"connection_timeout", "socket_timeout", "dial_timeout", "read_timeout", "socket_keepalive"}
	parts := make([]string, 0, len(options))
	for _, key := range keys {
		if value, ok := options[key]; ok && strings.TrimSpace(value) != "" {
			parts = append(parts, key+"="+strings.TrimSpace(value))
		}
	}
	return strings.Join(parts, "\n")
}
