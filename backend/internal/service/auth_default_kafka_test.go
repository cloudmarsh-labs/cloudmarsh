package service

import (
	"testing"
	"time"
)

func TestDefaultKafkaSourceUsesBundledServiceDefaults(t *testing.T) {
	for _, key := range []string{
		"DEFAULT_KAFKA_SOURCE_ENABLED",
		"DEFAULT_KAFKA_SOURCE_HOST",
		"DEFAULT_KAFKA_SOURCE_PORT",
		"DEFAULT_KAFKA_SOURCE_BROKERS",
		"DEFAULT_KAFKA_SOURCE_DATABASE",
		"DEFAULT_KAFKA_SOURCE_TOPIC",
		"DEFAULT_KAFKA_SOURCE_CONSUMER_GROUP",
		"DEFAULT_KAFKA_SOURCE_SECURITY_PROTOCOL",
		"DEFAULT_KAFKA_SOURCE_USERNAME",
		"DEFAULT_KAFKA_SOURCE_PASSWORD",
	} {
		t.Setenv(key, "")
	}
	source := defaultKafkaSource(time.Unix(123, 0))
	if source.ID != "source-default-kafka" || string(source.Type) != "kafka" {
		t.Fatalf("unexpected default source identity: %+v", source)
	}
	if source.Host != "lakehouse-kafka" || source.Port != 9092 || source.Brokers != "lakehouse-kafka:9092" {
		t.Fatalf("unexpected bundled Kafka endpoint: %+v", source)
	}
	if source.Protocol != "tcp" || source.SecurityProtocol != "PLAINTEXT" {
		t.Fatalf("unexpected Kafka protocol: %+v", source)
	}
	if source.DatabaseName != "kafka" || source.Topic != "lakehouse-events" || source.ConsumerGroup != "lakehouse-platform" {
		t.Fatalf("unexpected Kafka metadata: %+v", source)
	}
}

func TestDefaultKafkaSourceHonorsEndpointOverrides(t *testing.T) {
	t.Setenv("DEFAULT_KAFKA_SOURCE_BROKERS", "broker-a:19092,broker-b:19093")
	t.Setenv("DEFAULT_KAFKA_SOURCE_TOPIC", "orders")
	t.Setenv("DEFAULT_KAFKA_SOURCE_CONSUMER_GROUP", "orders-reader")
	t.Setenv("DEFAULT_KAFKA_SOURCE_SECURITY_PROTOCOL", "sasl_ssl")
	t.Setenv("DEFAULT_KAFKA_SOURCE_USERNAME", "reader")
	t.Setenv("DEFAULT_KAFKA_SOURCE_PASSWORD", "secret")

	source := defaultKafkaSource(time.Unix(123, 0))
	if source.Host != "broker-a" || source.Port != 19092 || source.Brokers != "broker-a:19092,broker-b:19093" {
		t.Fatalf("endpoint overrides were not applied: %+v", source)
	}
	if source.Topic != "orders" || source.ConsumerGroup != "orders-reader" || source.SecurityProtocol != "SASL_SSL" {
		t.Fatalf("Kafka metadata overrides were not applied: %+v", source)
	}
	if source.Username != "reader" || source.Password != "secret" {
		t.Fatalf("Kafka credentials were not applied: %+v", source)
	}
}
