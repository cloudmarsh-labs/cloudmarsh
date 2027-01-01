package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestKafkaConsumerGroupGeneratedFromFullJobID(t *testing.T) {
	first := applyKafkaConsumerGroupDefaultOnCreate(CreateJobInput{
		Kafka: domain.KafkaJobConfig{
			StartupMode: "earliest-offset",
			Fields:      []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
		},
	}, "job-1730000000000000001")
	second := applyKafkaConsumerGroupDefaultOnCreate(CreateJobInput{
		Kafka: domain.KafkaJobConfig{
			StartupMode: "earliest-offset",
			Fields:      []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
		},
	}, "job-1730000000000000002")
	if first.Kafka.ConsumerGroup != "lakehouse-job-1730000000000000001" {
		t.Fatalf("first generated group = %q", first.Kafka.ConsumerGroup)
	}
	if second.Kafka.ConsumerGroup != "lakehouse-job-1730000000000000002" {
		t.Fatalf("second generated group = %q", second.Kafka.ConsumerGroup)
	}
	if first.Kafka.ConsumerGroup == second.Kafka.ConsumerGroup {
		t.Fatalf("generated groups must be unique per job: %q", first.Kafka.ConsumerGroup)
	}
	if first.CDC.Kafka == nil || first.CDC.Kafka.ConsumerGroup != first.Kafka.ConsumerGroup {
		t.Fatalf("nested Kafka config not populated: %+v", first.CDC.Kafka)
	}
}

func TestKafkaConsumerGroupExplicitValueWinsTopLevelAndNested(t *testing.T) {
	topLevel := applyKafkaConsumerGroupDefaultOnCreate(CreateJobInput{
		Kafka: domain.KafkaJobConfig{ConsumerGroup: "explicit-top"},
		CDC: domain.CDCConfig{Kafka: &domain.KafkaJobConfig{
			ConsumerGroup: "explicit-nested",
		}},
	}, "job-explicit-top")
	if topLevel.Kafka.ConsumerGroup != "explicit-top" {
		t.Fatalf("top-level explicit group lost: %q", topLevel.Kafka.ConsumerGroup)
	}
	if topLevel.CDC.Kafka == nil || topLevel.CDC.Kafka.ConsumerGroup != "explicit-top" {
		t.Fatalf("nested config not aligned with explicit top-level group: %+v", topLevel.CDC.Kafka)
	}

	nestedOnly := applyKafkaConsumerGroupDefaultOnCreate(CreateJobInput{
		CDC: domain.CDCConfig{Kafka: &domain.KafkaJobConfig{
			ConsumerGroup: "explicit-nested",
			StartupMode:   "latest-offset",
			Fields:        []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
		}},
	}, "job-explicit-nested")
	if nestedOnly.Kafka.ConsumerGroup != "explicit-nested" {
		t.Fatalf("nested explicit group lost: %q", nestedOnly.Kafka.ConsumerGroup)
	}

	topFieldsNestedGroup := applyKafkaConsumerGroupDefaultOnCreate(CreateJobInput{
		Kafka: domain.KafkaJobConfig{
			Fields: []domain.KafkaField{{Name: "amount", DataType: "DOUBLE"}},
		},
		CDC: domain.CDCConfig{Kafka: &domain.KafkaJobConfig{
			ConsumerGroup: "explicit-nested",
		}},
	}, "job-merged")
	if topFieldsNestedGroup.Kafka.ConsumerGroup != "explicit-nested" {
		t.Fatalf("nested explicit group should win over empty top-level group: %q", topFieldsNestedGroup.Kafka.ConsumerGroup)
	}
	if len(topFieldsNestedGroup.Kafka.Fields) != 1 || topFieldsNestedGroup.Kafka.Fields[0].Name != "amount" {
		t.Fatalf("top-level fields lost during merge: %+v", topFieldsNestedGroup.Kafka.Fields)
	}
}

func TestKafkaConsumerGroupUpdatePreservesSavedGroupAndUsesJobIDFallback(t *testing.T) {
	existing := domain.SyncJob{
		ID: "job-existing-kafka",
		Kafka: &domain.KafkaJobConfig{
			ConsumerGroup: "saved-group",
			Fields:        []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
		},
	}
	updated := applyKafkaConsumerGroupDefaultOnUpdate(UpdateJobInput{
		Kafka: domain.KafkaJobConfig{
			Fields: []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
		},
	}, existing)
	if updated.Kafka.ConsumerGroup != "saved-group" {
		t.Fatalf("saved group was not preserved: %q", updated.Kafka.ConsumerGroup)
	}
	if updated.CDC.Kafka == nil || updated.CDC.Kafka.ConsumerGroup != "saved-group" {
		t.Fatalf("nested config did not receive saved group: %+v", updated.CDC.Kafka)
	}

	explicit := applyKafkaConsumerGroupDefaultOnUpdate(UpdateJobInput{
		Kafka: domain.KafkaJobConfig{ConsumerGroup: "new-explicit"},
	}, existing)
	if explicit.Kafka.ConsumerGroup != "new-explicit" {
		t.Fatalf("explicit update group lost: %q", explicit.Kafka.ConsumerGroup)
	}

	legacyWithoutGroup := domain.SyncJob{
		ID:    "job-legacy-kafka",
		Kafka: &domain.KafkaJobConfig{Fields: []domain.KafkaField{{Name: "id", DataType: "BIGINT"}}},
	}
	fallback := applyKafkaConsumerGroupDefaultOnUpdate(UpdateJobInput{
		Kafka: domain.KafkaJobConfig{Fields: []domain.KafkaField{{Name: "id", DataType: "BIGINT"}}},
	}, legacyWithoutGroup)
	if fallback.Kafka.ConsumerGroup != "lakehouse-job-legacy-kafka" {
		t.Fatalf("fallback update group = %q", fallback.Kafka.ConsumerGroup)
	}

	nestedSaved := domain.SyncJob{
		ID:    "job-nested-saved",
		Kafka: &domain.KafkaJobConfig{},
		CDC:   domain.CDCConfig{Kafka: &domain.KafkaJobConfig{ConsumerGroup: "nested-saved-group"}},
	}
	nestedUpdated := applyKafkaConsumerGroupDefaultOnUpdate(UpdateJobInput{
		Kafka: domain.KafkaJobConfig{Fields: []domain.KafkaField{{Name: "id", DataType: "BIGINT"}}},
	}, nestedSaved)
	if nestedUpdated.Kafka.ConsumerGroup != "nested-saved-group" {
		t.Fatalf("nested saved group was not preserved: %q", nestedUpdated.Kafka.ConsumerGroup)
	}
}

func TestKafkaConsumerGroupUpdateLeavesNonKafkaJobUnchanged(t *testing.T) {
	input := UpdateJobInput{
		Kafka: domain.KafkaJobConfig{ConsumerGroup: ""},
		CDC:   domain.CDCConfig{Kafka: &domain.KafkaJobConfig{StartupMode: "latest-offset"}},
	}
	updated := applyKafkaConsumerGroupDefaultOnUpdate(input, domain.SyncJob{
		ID:              "job-mysql",
		CreationPurpose: domain.CreationPurposeCDC,
		CDC:             domain.CDCConfig{Enabled: true},
	})
	if updated.Kafka.ConsumerGroup != "" {
		t.Fatalf("non-Kafka job group was changed: %q", updated.Kafka.ConsumerGroup)
	}
	if updated.CDC.Kafka == nil || updated.CDC.Kafka.StartupMode != "latest-offset" {
		t.Fatalf("non-Kafka nested config changed: %+v", updated.CDC.Kafka)
	}
}

func TestNormalizeKafkaJobConfigDoesNotReuseSourceConsumerGroup(t *testing.T) {
	_, _, err := normalizeKafkaJobConfig(domain.KafkaJobConfig{
		StartupMode: "earliest-offset",
		Fields:      []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
	}, domain.SourceInstance{
		Type:          domain.SourceTypeKafka,
		Topic:         "orders",
		ConsumerGroup: "source-default-group",
	}, domain.SourceTable{TableName: "orders"})
	if err == nil {
		t.Fatal("empty task consumer group must not fall back to source consumer group")
	}
}
