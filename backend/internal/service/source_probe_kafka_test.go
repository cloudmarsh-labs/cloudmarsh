package service

import (
	"context"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestNewSourceProbeSupportsKafka(t *testing.T) {
	probe, err := newSourceProbe(domain.SourceInstance{
		ID:               "source-kafka",
		Type:             domain.SourceTypeKafka,
		Brokers:          "lakehouse-kafka:9092",
		Host:             "lakehouse-kafka",
		Port:             9092,
		DatabaseName:     "kafka",
		Topic:            "events",
		ConsumerGroup:    "group",
		SecurityProtocol: "PLAINTEXT",
	})
	if err != nil {
		t.Fatal(err)
	}
	kafkaProbe, ok := probe.(kafkaSourceProbe)
	if !ok {
		t.Fatalf("newSourceProbe() returned %T, want kafkaSourceProbe", probe)
	}
	got, err := kafkaProbe.DiscoverDatabases(context.Background())
	if err != nil || len(got) != 1 || got[0] != "kafka" {
		t.Fatalf("DiscoverDatabases() = %#v, %v", got, err)
	}
}
