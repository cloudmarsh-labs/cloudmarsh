package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestNormalizeKafkaCreateInputUsesTCPAndCanonicalDefaults(t *testing.T) {
	input, err := normalizeCreateSourceInput(CreateSourceInput{
		Name:          " Orders ",
		Type:          domain.SourceTypeKafka,
		Brokers:       " broker-a:9092, broker-b ",
		Topic:         " orders.events ",
		ConsumerGroup: " lakehouse-sync ",
		ConnectionOptions: "auto.offset.reset=earliest\n" +
			"sasl.mechanism=SCRAM-SHA-512",
	})
	if err != nil {
		t.Fatal(err)
	}
	if input.Name != "Orders" || input.Protocol != "tcp" || input.Host != "broker-a" || input.Port != 9092 {
		t.Fatalf("unexpected normalized endpoint: %+v", input)
	}
	if input.Brokers != "broker-a:9092,broker-b:9092" || input.DatabaseName != "kafka" {
		t.Fatalf("unexpected normalized Kafka metadata: %+v", input)
	}
	if input.SecurityProtocol != "PLAINTEXT" || input.ConnectionOptions != "auto.offset.reset=earliest\nsasl.mechanism=SCRAM-SHA-512" {
		t.Fatalf("unexpected normalized security/options: %+v", input)
	}
}

func TestNormalizeKafkaRejectsHTTPBrokerURL(t *testing.T) {
	_, err := normalizeCreateSourceInput(CreateSourceInput{
		Name:          "Kafka",
		Type:          domain.SourceTypeKafka,
		Brokers:       "https://kafka.example:9092",
		Topic:         "events",
		ConsumerGroup: "group",
	})
	if err == nil {
		t.Fatal("expected HTTP broker URL to be rejected")
	}
}

func TestNormalizeKafkaUpdateKeepsExistingOptionalFields(t *testing.T) {
	input, err := normalizeUpdateSourceInput(domain.SourceInstance{
		Type:             domain.SourceTypeKafka,
		Name:             "Existing",
		Brokers:          "lakehouse-kafka:9092",
		Host:             "lakehouse-kafka",
		Port:             9092,
		DatabaseName:     "kafka",
		Topic:            "events",
		ConsumerGroup:    "group",
		SecurityProtocol: "SASL_PLAINTEXT",
		Username:         "reader",
		Password:         "secret",
	}, UpdateSourceInput{Type: domain.SourceTypeKafka})
	if err != nil {
		t.Fatal(err)
	}
	if input.Brokers != "lakehouse-kafka:9092" || input.Topic != "events" || input.ConsumerGroup != "group" || input.SecurityProtocol != "SASL_PLAINTEXT" || input.Password != "secret" {
		t.Fatalf("existing Kafka fields were not retained: %+v", input)
	}
}
