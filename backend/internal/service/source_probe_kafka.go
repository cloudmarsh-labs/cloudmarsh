package service

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl"
	"github.com/segmentio/kafka-go/sasl/plain"
	"github.com/segmentio/kafka-go/sasl/scram"

	"lakehouse-platform/backend/internal/domain"
)

type kafkaSourceProbe struct {
	source              domain.SourceInstance
	defaultDatabaseName string
}

func (p kafkaSourceProbe) Ping(ctx context.Context) error {
	brokers, err := kafkaProbeBrokers(p.source)
	if err != nil {
		return err
	}
	dialer, err := kafkaProbeDialer(p.source, brokers[0])
	if err != nil {
		return err
	}
	conn, err := dialer.DialContext(ctx, "tcp", brokers[0])
	if err != nil {
		return fmt.Errorf("dial Kafka broker %s: %w", brokers[0], err)
	}
	defer conn.Close()
	if topic := strings.TrimSpace(p.source.Topic); topic != "" {
		if _, err := conn.ReadPartitions(topic); err != nil {
			return fmt.Errorf("probe Kafka topic %q: %w", topic, err)
		}
	}
	return nil
}

func (p kafkaSourceProbe) DiscoverDatabases(context.Context) ([]string, error) {
	databaseName := strings.TrimSpace(p.source.DatabaseName)
	if databaseName == "" {
		databaseName = defaultKafkaDatabase
	}
	return []string{databaseName}, nil
}

func (p kafkaSourceProbe) Discover(ctx context.Context) ([]domain.SourceTable, error) {
	topic := strings.TrimSpace(p.source.Topic)
	if topic == "" {
		return nil, fmt.Errorf("Kafka 数据源需要填写 Topic")
	}
	brokers, err := kafkaProbeBrokers(p.source)
	if err != nil {
		return nil, err
	}
	dialer, err := kafkaProbeDialer(p.source, brokers[0])
	if err != nil {
		return nil, err
	}
	conn, err := dialer.DialContext(ctx, "tcp", brokers[0])
	if err != nil {
		return nil, fmt.Errorf("dial Kafka broker %s: %w", brokers[0], err)
	}
	defer conn.Close()
	partitions, err := conn.ReadPartitions(topic)
	if err != nil {
		return nil, fmt.Errorf("discover Kafka topic %q: %w", topic, err)
	}
	if len(partitions) == 0 {
		return nil, fmt.Errorf("Kafka topic %q has no partitions", topic)
	}
	databaseName := strings.TrimSpace(p.source.DatabaseName)
	if databaseName == "" {
		databaseName = strings.TrimSpace(p.defaultDatabaseName)
	}
	if databaseName == "" {
		databaseName = defaultKafkaDatabase
	}
	return []domain.SourceTable{{
		ID:               stableTableIDForDatabase(p.source.ID, p.defaultDatabaseName, databaseName, topic),
		SourceID:         p.source.ID,
		DatabaseName:     databaseName,
		TableName:        topic,
		Columns:          []domain.SourceColumn{},
		Indexes:          []domain.SourceIndex{},
		LastDiscoveredAt: time.Now(),
	}}, nil
}

func kafkaProbeBrokers(source domain.SourceInstance) ([]string, error) {
	brokers, _, _, err := normalizeKafkaBrokerList(source.Brokers, source.Host, source.Port)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(brokers, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			result = append(result, strings.TrimSpace(part))
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("Kafka 数据源需要填写 Brokers")
	}
	return result, nil
}

func kafkaProbeDialer(source domain.SourceInstance, broker string) (*kafka.Dialer, error) {
	protocol, err := normalizeKafkaSecurityProtocol(source.SecurityProtocol)
	if err != nil {
		return nil, err
	}
	options, err := parseKafkaConnectionOptions(source.ConnectionOptions)
	if err != nil {
		return nil, err
	}
	dialer := &kafka.Dialer{Timeout: 5 * time.Second, DualStack: true}
	if strings.HasSuffix(protocol, "SSL") {
		tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
		if value := options.values["tls.insecure.skip.verify"]; strings.EqualFold(value, "true") {
			tlsConfig.InsecureSkipVerify = true // user-selected for private/self-signed Kafka certificates
		}
		if serverName := strings.TrimSpace(options.values["tls.server.name"]); serverName != "" {
			tlsConfig.ServerName = serverName
		}
		dialer.TLS = tlsConfig
	}
	if strings.HasPrefix(protocol, "SASL_") {
		mechanism, err := kafkaSASLMechanism(source, options)
		if err != nil {
			return nil, err
		}
		dialer.SASLMechanism = mechanism
	}
	return dialer, nil
}

func kafkaSASLMechanism(source domain.SourceInstance, options kafkaConnectionOptions) (sasl.Mechanism, error) {
	mechanismName := strings.ToUpper(strings.TrimSpace(options.values["sasl.mechanism"]))
	if mechanismName == "" {
		mechanismName = "PLAIN"
	}
	switch mechanismName {
	case "PLAIN":
		return plain.Mechanism{Username: source.Username, Password: source.Password}, nil
	case "SCRAM-SHA-256":
		return scram.Mechanism(scram.SHA256, source.Username, source.Password)
	case "SCRAM-SHA-512":
		return scram.Mechanism(scram.SHA512, source.Username, source.Password)
	default:
		return nil, fmt.Errorf("Kafka SASL mechanism %q 暂不支持，请使用 PLAIN、SCRAM-SHA-256 或 SCRAM-SHA-512", mechanismName)
	}
}

func kafkaBrokerAddress(host string, port int) string {
	if strings.Contains(host, ":") {
		return net.JoinHostPort(host, strconv.Itoa(port))
	}
	return host + ":" + strconv.Itoa(port)
}
