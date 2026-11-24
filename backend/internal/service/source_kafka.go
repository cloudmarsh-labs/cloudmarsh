package service

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const (
	defaultKafkaPort          = 9092
	defaultKafkaDatabase      = "kafka"
	defaultKafkaTopic         = "lakehouse-events"
	defaultKafkaConsumerGroup = "lakehouse-platform"
)

type kafkaConnectionOptions struct {
	values          map[string]string
	normalizedInput string
}

// normalizeKafkaCreateInput canonicalizes the broker list and the fields used
// by Kafka clients. Host/port are retained as a compatibility projection of
// the first broker because SourceInstance predates the brokers field.
func normalizeKafkaCreateInput(input CreateSourceInput) (CreateSourceInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Host = strings.TrimSpace(input.Host)
	input.Brokers = strings.TrimSpace(input.Brokers)
	input.Topic = strings.TrimSpace(input.Topic)
	input.ConsumerGroup = strings.TrimSpace(input.ConsumerGroup)
	input.DatabaseName = strings.TrimSpace(input.DatabaseName)
	input.Username = strings.TrimSpace(input.Username)
	input.Password = strings.TrimSpace(input.Password)
	input.Protocol = "tcp"

	if input.Name == "" {
		return input, errors.New("Kafka 数据源需要填写名称")
	}
	brokers, firstHost, firstPort, err := normalizeKafkaBrokerList(input.Brokers, input.Host, input.Port)
	if err != nil {
		return input, err
	}
	input.Brokers = brokers
	input.Host = firstHost
	input.Port = firstPort
	if input.DatabaseName == "" {
		input.DatabaseName = defaultKafkaDatabase
	}
	if input.Topic == "" {
		return input, errors.New("Kafka 数据源需要填写 Topic")
	}
	if input.ConsumerGroup == "" {
		return input, errors.New("Kafka 数据源需要填写 Consumer Group")
	}
	input.SecurityProtocol, err = normalizeKafkaSecurityProtocol(input.SecurityProtocol)
	if err != nil {
		return input, err
	}
	options, err := parseKafkaConnectionOptions(input.ConnectionOptions)
	if err != nil {
		return input, err
	}
	input.ConnectionOptions = options.normalizedInput
	return input, nil
}

func normalizeKafkaUpdateInput(existing domain.SourceInstance, input UpdateSourceInput) (UpdateSourceInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Host = strings.TrimSpace(input.Host)
	input.Brokers = strings.TrimSpace(input.Brokers)
	input.Topic = strings.TrimSpace(input.Topic)
	input.ConsumerGroup = strings.TrimSpace(input.ConsumerGroup)
	input.DatabaseName = strings.TrimSpace(input.DatabaseName)
	input.Username = strings.TrimSpace(input.Username)
	input.Password = strings.TrimSpace(input.Password)
	input.Protocol = "tcp"

	if input.Name == "" {
		input.Name = strings.TrimSpace(existing.Name)
	}
	if input.Brokers == "" {
		input.Brokers = strings.TrimSpace(existing.Brokers)
	}
	if input.Host == "" {
		input.Host = strings.TrimSpace(existing.Host)
	}
	if input.Port == 0 {
		input.Port = existing.Port
	}
	if input.Topic == "" {
		input.Topic = strings.TrimSpace(existing.Topic)
	}
	if input.ConsumerGroup == "" {
		input.ConsumerGroup = strings.TrimSpace(existing.ConsumerGroup)
	}
	if input.DatabaseName == "" {
		input.DatabaseName = strings.TrimSpace(existing.DatabaseName)
	}
	if input.DatabaseName == "" {
		input.DatabaseName = defaultKafkaDatabase
	}
	if input.Username == "" {
		input.Username = strings.TrimSpace(existing.Username)
	}
	if input.Password == "" {
		input.Password = existing.Password
	}
	if strings.TrimSpace(input.SecurityProtocol) == "" {
		input.SecurityProtocol = existing.SecurityProtocol
	}
	if strings.TrimSpace(input.ConnectionOptions) == "" {
		input.ConnectionOptions = existing.ConnectionOptions
	}

	if input.Name == "" {
		return input, errors.New("Kafka 数据源需要填写名称")
	}
	brokers, firstHost, firstPort, err := normalizeKafkaBrokerList(input.Brokers, input.Host, input.Port)
	if err != nil {
		return input, err
	}
	input.Brokers = brokers
	input.Host = firstHost
	input.Port = firstPort
	if input.Topic == "" {
		return input, errors.New("Kafka 数据源需要填写 Topic")
	}
	if input.ConsumerGroup == "" {
		return input, errors.New("Kafka 数据源需要填写 Consumer Group")
	}
	input.SecurityProtocol, err = normalizeKafkaSecurityProtocol(input.SecurityProtocol)
	if err != nil {
		return input, err
	}
	options, err := parseKafkaConnectionOptions(input.ConnectionOptions)
	if err != nil {
		return input, err
	}
	input.ConnectionOptions = options.normalizedInput
	return input, nil
}

func normalizeKafkaSecurityProtocol(value string) (string, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "-", "_")
	if value == "" {
		return string(domain.KafkaSecurityProtocolPlaintext), nil
	}
	switch domain.KafkaSecurityProtocol(value) {
	case domain.KafkaSecurityProtocolPlaintext,
		domain.KafkaSecurityProtocolSSL,
		domain.KafkaSecurityProtocolSASLPlaintext,
		domain.KafkaSecurityProtocolSASLSSL:
		return value, nil
	default:
		return "", fmt.Errorf("Kafka security protocol %q 不支持，请使用 PLAINTEXT、SSL、SASL_PLAINTEXT 或 SASL_SSL", value)
	}
}

// normalizeKafkaBrokerList accepts comma/newline separated host[:port] values.
// A missing port means the Kafka TCP default 9092. URL schemes are rejected so
// an HTTP/HTTPS endpoint cannot accidentally be used as a broker address.
func normalizeKafkaBrokerList(raw, fallbackHost string, fallbackPort int) (string, string, int, error) {
	parts := strings.FieldsFunc(strings.TrimSpace(raw), func(r rune) bool { return r == ',' || r == '\n' || r == '\r' })
	if len(parts) == 0 && strings.TrimSpace(fallbackHost) != "" {
		port := fallbackPort
		if port == 0 {
			port = defaultKafkaPort
		}
		parts = []string{net.JoinHostPort(strings.TrimSpace(fallbackHost), strconv.Itoa(port))}
	}
	if len(parts) == 0 {
		return "", "", 0, errors.New("Kafka 数据源需要填写 Brokers")
	}

	seen := make(map[string]struct{}, len(parts))
	normalized := make([]string, 0, len(parts))
	firstHost, firstPort := "", 0
	for _, rawPart := range parts {
		part := strings.TrimSpace(rawPart)
		if part == "" {
			continue
		}
		if strings.Contains(part, "://") {
			return "", "", 0, fmt.Errorf("Kafka broker %q 必须是 TCP host:port，不能使用 HTTP/HTTPS URL", part)
		}
		host, port, err := splitKafkaBroker(part)
		if err != nil {
			return "", "", 0, err
		}
		canonical := net.JoinHostPort(host, strconv.Itoa(port))
		if _, exists := seen[canonical]; exists {
			continue
		}
		seen[canonical] = struct{}{}
		normalized = append(normalized, canonical)
		if firstHost == "" {
			firstHost, firstPort = host, port
		}
	}
	if len(normalized) == 0 {
		return "", "", 0, errors.New("Kafka 数据源需要填写 Brokers")
	}
	return strings.Join(normalized, ","), firstHost, firstPort, nil
}

func splitKafkaBroker(value string) (string, int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", 0, errors.New("Kafka broker 地址不能为空")
	}
	if host, portText, err := net.SplitHostPort(value); err == nil {
		return validateKafkaBrokerHostPort(host, portText, value)
	}
	// A bare hostname (or an IPv6 literal without a port) receives 9092. An
	// explicit colon with an invalid/missing port is still rejected.
	if strings.Count(value, ":") == 1 {
		return "", 0, fmt.Errorf("Kafka broker %q 端口格式错误，请使用 host:port", value)
	}
	host := strings.TrimSpace(strings.Trim(value, "[]"))
	if host == "" || strings.ContainsAny(host, " \t") {
		return "", 0, fmt.Errorf("Kafka broker %q 主机格式错误", value)
	}
	return host, defaultKafkaPort, nil
}

func validateKafkaBrokerHostPort(host, portText, original string) (string, int, error) {
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, " \t") {
		return "", 0, fmt.Errorf("Kafka broker %q 主机格式错误", original)
	}
	port, err := strconv.Atoi(strings.TrimSpace(portText))
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("Kafka broker %q 端口必须是 1-65535", original)
	}
	return host, port, nil
}

func parseKafkaConnectionOptions(raw string) (kafkaConnectionOptions, error) {
	result := kafkaConnectionOptions{values: map[string]string{}}
	parts := strings.FieldsFunc(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "?")), func(r rune) bool {
		return r == '&' || r == ';' || r == '\n' || r == '\r'
	})
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, value, ok := strings.Cut(part, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return result, fmt.Errorf("Kafka 连接参数 %q 格式错误，请使用 key=value", part)
		}
		result.values[key] = value
	}
	keys := make([]string, 0, len(result.values))
	for key := range result.values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts = parts[:0]
	for _, key := range keys {
		parts = append(parts, key+"="+result.values[key])
	}
	result.normalizedInput = strings.Join(parts, "\n")
	return result, nil
}
