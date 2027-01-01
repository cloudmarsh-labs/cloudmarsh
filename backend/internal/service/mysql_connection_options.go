package service

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
)

type mysqlConnectionOptions struct {
	values          map[string]string
	normalizedInput string
}

var mysqlConnectionOptionCanonicalKeys = map[string]string{
	"sslmode":                 "sslMode",
	"allowpublickeyretrieval": "allowPublicKeyRetrieval",
	"charset":                 "charset",
	"parsetime":               "parseTime",
	"loc":                     "loc",
	"timeout":                 "timeout",
	"readtimeout":             "readTimeout",
	"writetimeout":            "writeTimeout",
	"tls":                     "tls",
	"allowcleartextpasswords": "allowCleartextPasswords",
	"connecttimeout":          "connectTimeout",
	"sockettimeout":           "socketTimeout",
	"servertimezone":          "serverTimezone",
	"characterencoding":       "characterEncoding",
}

var mysqlCredentialOptionKeys = map[string]struct{}{
	"user": {}, "username": {}, "password": {}, "passwd": {}, "pwd": {},
	"host": {}, "hostname": {}, "port": {}, "database": {}, "dbname": {},
	"db": {}, "schema": {}, "url": {}, "jdbcurl": {}, "driver": {},
}

func parseMySQLConnectionOptions(raw string) (mysqlConnectionOptions, error) {
	result := mysqlConnectionOptions{values: map[string]string{}}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return result, nil
	}
	if strings.ContainsRune(raw, '\x00') {
		return result, fmt.Errorf("MySQL 连接参数包含非法字符")
	}
	parts := strings.FieldsFunc(strings.TrimPrefix(raw, "?"), func(r rune) bool {
		return r == '&' || r == ';' || r == '\n' || r == '\r'
	})
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		key, value, ok := strings.Cut(trimmed, "=")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		lowerKey := strings.ToLower(key)
		if _, credential := mysqlCredentialOptionKeys[lowerKey]; credential {
			return result, fmt.Errorf("MySQL 连接参数不允许覆盖连接凭据")
		}
		if !ok || key == "" || value == "" {
			return result, fmt.Errorf("MySQL 连接参数格式错误，请使用每行 key=value")
		}
		if !isSafeMySQLOptionKey(key) {
			return result, fmt.Errorf("MySQL 连接参数格式无效")
		}
		canonicalKey, supported := mysqlConnectionOptionCanonicalKeys[lowerKey]
		if !supported {
			return result, fmt.Errorf("MySQL 连接参数 %q 暂不支持", key)
		}
		normalizedValue, err := normalizeMySQLConnectionOptionValue(canonicalKey, value)
		if err != nil {
			return result, err
		}
		result.values[canonicalKey] = normalizedValue
	}
	if _, hasSSLMode := result.values["sslMode"]; hasSSLMode {
		if _, hasTLS := result.values["tls"]; hasTLS {
			return result, fmt.Errorf("MySQL 连接参数 sslMode 与 tls 不能同时配置")
		}
	}
	result.normalizedInput = formatMySQLConnectionOptions(result.values)
	return result, nil
}

func isSafeMySQLOptionKey(key string) bool {
	if key == "" || len(key) > 64 {
		return false
	}
	for index, r := range key {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (index > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func isSafeMySQLOptionToken(value string, allowedExtra string) bool {
	if value == "" || len(value) > 128 || strings.Contains(value, "..") {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		if strings.ContainsRune(allowedExtra, r) {
			continue
		}
		return false
	}
	return true
}

func normalizeMySQLConnectionOptionValue(key, value string) (string, error) {
	switch key {
	case "sslMode":
		normalized := strings.ToUpper(strings.TrimSpace(value))
		switch normalized {
		case "DISABLED", "PREFERRED", "REQUIRED", "VERIFY_CA", "VERIFY_IDENTITY":
			return normalized, nil
		default:
			return "", fmt.Errorf("MySQL 连接参数 sslMode 只能是 DISABLED、PREFERRED、REQUIRED、VERIFY_CA 或 VERIFY_IDENTITY")
		}
	case "allowPublicKeyRetrieval", "parseTime", "allowCleartextPasswords":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true":
			return "true", nil
		case "false":
			return "false", nil
		default:
			return "", fmt.Errorf("MySQL 连接参数 %s 只能是 true 或 false", key)
		}
	case "charset", "characterEncoding":
		if !isSafeMySQLOptionToken(value, "_-") {
			return "", fmt.Errorf("MySQL 连接参数 %s 无效", key)
		}
		return value, nil
	case "loc":
		if !isSafeMySQLOptionToken(value, "_+-/") {
			return "", fmt.Errorf("MySQL 连接参数 loc 无效")
		}
		if _, err := time.LoadLocation(value); err != nil {
			return "", fmt.Errorf("MySQL 连接参数 loc 无效")
		}
		return value, nil
	case "serverTimezone":
		if !isSafeMySQLOptionToken(value, "_+-./") {
			return "", fmt.Errorf("MySQL 连接参数 serverTimezone 无效")
		}
		return value, nil
	case "timeout", "readTimeout", "writeTimeout":
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return "", fmt.Errorf("MySQL 连接参数 %s 必须是有效的 Go 时长", key)
		}
		return duration.String(), nil
	case "connectTimeout", "socketTimeout":
		if !isUnsignedInteger(value) {
			return "", fmt.Errorf("MySQL 连接参数 %s 必须是正整数毫秒", key)
		}
		millis, err := strconv.ParseInt(value, 10, 64)
		if err != nil || millis <= 0 {
			return "", fmt.Errorf("MySQL 连接参数 %s 必须是正整数毫秒", key)
		}
		return strconv.FormatInt(millis, 10), nil
	case "tls":
		normalized := strings.ToLower(strings.TrimSpace(value))
		switch normalized {
		case "true", "false", "skip-verify", "preferred":
			return normalized, nil
		default:
			return "", fmt.Errorf("MySQL 连接参数 tls 无效")
		}
	default:
		return "", fmt.Errorf("MySQL 连接参数 %s 暂不支持", key)
	}
}

func formatMySQLConnectionOptions(values map[string]string) string {
	if len(values) == 0 {
		return ""
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+values[key])
	}
	return strings.Join(parts, "\n")
}

func (o mysqlConnectionOptions) cloneValues() map[string]string {
	values := make(map[string]string, len(o.values)+2)
	for key, value := range o.values {
		values[key] = value
	}
	return values
}

func (o mysqlConnectionOptions) withCreateDefaults() mysqlConnectionOptions {
	values := o.cloneValues()
	if _, ok := values["allowPublicKeyRetrieval"]; !ok {
		values["allowPublicKeyRetrieval"] = "false"
	}
	if _, hasSSLMode := values["sslMode"]; !hasSSLMode {
		if _, hasTLS := values["tls"]; !hasTLS {
			values["sslMode"] = "PREFERRED"
		}
	}
	result := mysqlConnectionOptions{values: values}
	result.normalizedInput = formatMySQLConnectionOptions(values)
	return result
}

func normalizeMySQLConnectionOptions(raw string) (string, error) {
	options, err := parseMySQLConnectionOptions(raw)
	if err != nil {
		return "", err
	}
	return options.normalizedInput, nil
}

func normalizeMySQLConnectionOptionsForCreate(raw string) (string, error) {
	options, err := parseMySQLConnectionOptions(raw)
	if err != nil {
		return "", err
	}
	return options.withCreateDefaults().normalizedInput, nil
}

func mergeMySQLConnectionOptions(base, override mysqlConnectionOptions) mysqlConnectionOptions {
	values := base.cloneValues()
	for key, value := range override.values {
		values[key] = value
	}
	// A task override that switches between the legacy tls parameter and the
	// canonical sslMode replaces the inherited setting instead of producing a
	// conflicting DSN/JDBC configuration.
	if _, hasTLS := values["tls"]; hasTLS {
		if _, overrideSSL := override.values["sslMode"]; overrideSSL {
			delete(values, "tls")
		} else if _, baseSSL := base.values["sslMode"]; baseSSL {
			delete(values, "sslMode")
		}
	}
	result := mysqlConnectionOptions{values: values}
	result.normalizedInput = formatMySQLConnectionOptions(values)
	return result
}

func effectiveMySQLConnectionOptions(sourceRaw, taskRaw string) (mysqlConnectionOptions, error) {
	source, err := parseMySQLConnectionOptions(sourceRaw)
	if err != nil {
		return mysqlConnectionOptions{}, err
	}
	task, err := parseMySQLConnectionOptions(taskRaw)
	if err != nil {
		return mysqlConnectionOptions{}, err
	}
	return mergeMySQLConnectionOptions(source, task), nil
}

func (o mysqlConnectionOptions) effectiveSSLMode() string {
	if value, ok := o.values["sslMode"]; ok {
		return value
	}
	if value, ok := o.values["tls"]; ok {
		switch value {
		case "false":
			return "DISABLED"
		case "preferred":
			return "PREFERRED"
		case "skip-verify":
			return "REQUIRED"
		case "true":
			return "VERIFY_IDENTITY"
		}
	}
	return "PREFERRED"
}

func (o mysqlConnectionOptions) effectiveAllowPublicKeyRetrieval() bool {
	return o.values["allowPublicKeyRetrieval"] == "true"
}

func (o mysqlConnectionOptions) cdcSSLProperties() (string, string, string) {
	sslMode := o.effectiveSSLMode()
	allow := "false"
	if o.effectiveAllowPublicKeyRetrieval() {
		allow = "true"
	}
	return sslMode, allow, strings.ToLower(sslMode)
}

func sanitizedMySQLConnectionOptionsForPreview(raw string) string {
	options, err := parseMySQLConnectionOptions(raw)
	if err != nil {
		return ""
	}
	return options.sanitizedPreviewInput()
}

func (o mysqlConnectionOptions) sanitizedPreviewInput() string {
	values := o.cloneValues()
	if _, hasSSLMode := values["sslMode"]; !hasSSLMode {
		if _, hasTLS := values["tls"]; hasTLS {
			values["sslMode"] = o.effectiveSSLMode()
			delete(values, "tls")
		} else {
			values["sslMode"] = "PREFERRED"
		}
	}
	if _, ok := values["allowPublicKeyRetrieval"]; !ok {
		values["allowPublicKeyRetrieval"] = "false"
	}
	return formatMySQLConnectionOptions(values)
}

func (o mysqlConnectionOptions) cdcJDBCProperties() [][2]string {
	params := o.jdbcOptionParams()
	result := make([][2]string, 0, len(params))
	for _, key := range []string{"sslMode", "allowPublicKeyRetrieval", "connectTimeout", "socketTimeout", "serverTimezone", "characterEncoding"} {
		if value, ok := params[key]; ok {
			result = append(result, [2]string{key, value})
		}
	}
	return result
}

func (o mysqlConnectionOptions) applyGoConfig(cfg *mysqlDriver.Config, host string) error {
	for _, key := range sortedMySQLOptionKeys(o.values) {
		value := o.values[key]
		switch key {
		case "charset":
			cfg.Params["charset"] = value
		case "parseTime":
			cfg.ParseTime = value == "true"
		case "loc":
			location, err := time.LoadLocation(value)
			if err != nil {
				return fmt.Errorf("invalid MySQL loc option: %w", err)
			}
			cfg.Loc = location
		case "timeout":
			duration, err := time.ParseDuration(value)
			if err != nil {
				return fmt.Errorf("invalid MySQL timeout option: %w", err)
			}
			cfg.Timeout = duration
		case "readTimeout":
			duration, err := time.ParseDuration(value)
			if err != nil {
				return fmt.Errorf("invalid MySQL readTimeout option: %w", err)
			}
			cfg.ReadTimeout = duration
		case "writeTimeout":
			duration, err := time.ParseDuration(value)
			if err != nil {
				return fmt.Errorf("invalid MySQL writeTimeout option: %w", err)
			}
			cfg.WriteTimeout = duration
		case "allowCleartextPasswords":
			cfg.AllowCleartextPasswords = value == "true"
		case "connectTimeout", "socketTimeout", "serverTimezone", "characterEncoding", "allowPublicKeyRetrieval", "sslMode", "tls":
			// Handled separately below. connectTimeout/socketTimeout are JDBC
			// millisecond fields; serverTimezone/characterEncoding have no Go
			// driver equivalent; allowPublicKeyRetrieval has no Go driver
			// switch because go-sql-driver automatically requests the server
			// public key for caching_sha2_password when TLS is not active.
		}
	}
	if _, hasTimeout := o.values["timeout"]; !hasTimeout {
		if value, ok := o.values["connectTimeout"]; ok {
			millis, err := strconv.ParseInt(value, 10, 64)
			if err != nil || millis <= 0 {
				return fmt.Errorf("invalid MySQL connectTimeout option")
			}
			cfg.Timeout = time.Duration(millis) * time.Millisecond
		}
	}
	if value, ok := o.values["socketTimeout"]; ok {
		millis, err := strconv.ParseInt(value, 10, 64)
		if err != nil || millis <= 0 {
			return fmt.Errorf("invalid MySQL socketTimeout option")
		}
		timeout := time.Duration(millis) * time.Millisecond
		if _, hasRead := o.values["readTimeout"]; !hasRead {
			cfg.ReadTimeout = timeout
		}
		if _, hasWrite := o.values["writeTimeout"]; !hasWrite {
			cfg.WriteTimeout = timeout
		}
	}
	if _, hasTLS := o.values["tls"]; hasTLS {
		return applyMySQLGoTLSConfig(cfg, o.values["tls"], host)
	}
	return applyMySQLGoTLSConfig(cfg, o.effectiveSSLMode(), host)
}

func applyMySQLGoTLSConfig(cfg *mysqlDriver.Config, mode, host string) error {
	cfg.TLS = nil
	cfg.TLSConfig = ""
	switch mode {
	case "false", "DISABLED":
		cfg.TLSConfig = "false"
	case "preferred", "PREFERRED":
		cfg.TLSConfig = "preferred"
	case "skip-verify", "REQUIRED":
		cfg.TLSConfig = "skip-verify"
	case "true", "VERIFY_IDENTITY":
		tlsConfig, err := mysqlTLSConfigForMode("VERIFY_IDENTITY", host, nil)
		if err != nil {
			return err
		}
		cfg.TLS = tlsConfig
	case "VERIFY_CA":
		tlsConfig, err := mysqlTLSConfigForMode("VERIFY_CA", host, nil)
		if err != nil {
			return err
		}
		cfg.TLS = tlsConfig
	default:
		return fmt.Errorf("unsupported MySQL TLS mode")
	}
	return nil
}

func mysqlTLSConfigForMode(mode, host string, roots *x509.CertPool) (*tls.Config, error) {
	if roots == nil {
		systemRoots, err := x509.SystemCertPool()
		if err != nil || systemRoots == nil {
			systemRoots = x509.NewCertPool()
		}
		roots = systemRoots
	}
	switch mode {
	case "VERIFY_CA":
		return &tls.Config{
			MinVersion: tls.VersionTLS12,
			// Chain verification is performed in VerifyConnection without a
			// hostname check, matching Connector/J VERIFY_CA semantics.
			InsecureSkipVerify: true,
			VerifyConnection: func(state tls.ConnectionState) error {
				if len(state.PeerCertificates) == 0 {
					return fmt.Errorf("MySQL TLS peer did not provide certificates")
				}
				intermediates := x509.NewCertPool()
				for _, cert := range state.PeerCertificates[1:] {
					intermediates.AddCert(cert)
				}
				_, err := state.PeerCertificates[0].Verify(x509.VerifyOptions{
					Roots:         roots,
					Intermediates: intermediates,
					KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
				})
				return err
			},
		}, nil
	case "VERIFY_IDENTITY":
		return &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: strings.TrimSpace(host),
			RootCAs:    roots,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported MySQL TLS mode")
	}
}

func sortedMySQLOptionKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (o mysqlConnectionOptions) jdbcOptionParams() map[string]string {
	params := map[string]string{
		"sslMode":                 o.effectiveSSLMode(),
		"allowPublicKeyRetrieval": strconv.FormatBool(o.effectiveAllowPublicKeyRetrieval()),
	}
	if value, ok := o.values["connectTimeout"]; ok {
		params["connectTimeout"] = value
	} else if value, ok := o.values["timeout"]; ok {
		if millis := goDurationToMillis(value); millis != "" {
			params["connectTimeout"] = millis
		}
	}
	if value, ok := o.values["socketTimeout"]; ok {
		params["socketTimeout"] = value
	} else if value, ok := o.values["readTimeout"]; ok {
		if millis := goDurationToMillis(value); millis != "" {
			params["socketTimeout"] = millis
		}
	}
	if value, ok := o.values["serverTimezone"]; ok {
		params["serverTimezone"] = value
	}
	if value, ok := o.values["characterEncoding"]; ok {
		params["characterEncoding"] = normalizeMySQLJDBCCharset(value)
	} else if value, ok := o.values["charset"]; ok {
		params["characterEncoding"] = normalizeMySQLJDBCCharset(value)
	}
	return params
}

func normalizeMySQLJDBCCharset(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "utf8", "utf8mb3", "utf8mb4":
		return "UTF-8"
	default:
		return strings.TrimSpace(value)
	}
}

func goDurationToMillis(value string) string {
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return ""
	}
	millis := duration.Milliseconds()
	if millis <= 0 {
		millis = 1
	}
	return strconv.FormatInt(millis, 10)
}

func (o mysqlConnectionOptions) jdbcParams() map[string]string {
	params := o.jdbcOptionParams()
	if _, ok := params["serverTimezone"]; !ok {
		params["serverTimezone"] = "Asia/Shanghai"
	}
	params["zeroDateTimeBehavior"] = "convertToNull"
	params["tinyInt1isBit"] = "false"
	return params
}

func buildMySQLJDBCURL(sourceHost string, sourcePort int, databaseName, rawOptions string) (string, error) {
	options, err := parseMySQLConnectionOptions(rawOptions)
	if err != nil {
		return "", err
	}
	return options.jdbcURL(sourceHost, sourcePort, databaseName), nil
}

func (o mysqlConnectionOptions) jdbcURL(sourceHost string, sourcePort int, databaseName string) string {
	query := url.Values{}
	for key, value := range o.jdbcParams() {
		query.Set(key, value)
	}
	base := fmt.Sprintf("jdbc:mysql://%s:%d/%s", sourceHost, sourcePort, url.PathEscape(strings.TrimSpace(databaseName)))
	return base + "?" + query.Encode()
}
