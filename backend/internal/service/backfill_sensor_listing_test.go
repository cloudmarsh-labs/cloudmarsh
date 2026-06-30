package service

import (
	"encoding/json"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestMapBackfillSensorEventSlimsResponseForEventsPage(t *testing.T) {
	previous := currentBackfillTimeLocation()
	configureBackfillTimeLocation("UTC")
	t.Cleanup(func() {
		backfillTimeLocationMu.Lock()
		backfillTimeLocation = previous
		backfillTimeLocationMu.Unlock()
	})

	event := domain.BackfillSensorEvent{
		ID:                "evt-1",
		SensorID:          "sensor-1",
		Catalog:           "lakehouse",
		DatabaseName:      "ads",
		Table:             "orders",
		TimeField:         "biz_time",
		Granularity:       domain.BackfillSensorGranularityDay,
		TimeBucketValue:   "2026-06-29",
		SnapshotID:        "1001",
		Operation:         "append",
		TriggerType:       domain.BackfillSensorTriggerJob,
		TriggerTargetID:   "job-1",
		TriggerTargetName: "Orders Daily",
		Status:            domain.BackfillSensorEventStatusTriggered,
		RunID:             "run-1",
		Summary:           "triggered",
		HappenedAt:        time.Date(2026, 6, 29, 8, 30, 0, 0, time.UTC),
		CreatedAt:         time.Date(2026, 6, 29, 8, 31, 0, 0, time.UTC),
		UpdatedAt:         time.Date(2026, 6, 29, 8, 32, 0, 0, time.UTC),
	}

	view := mapBackfillSensorEvent(event)

	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("json.Marshal(view) error = %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("json.Unmarshal(view) error = %v", err)
	}

	assertJSONKeyAbsent(t, payload, "sensorId")
	assertJSONKeyAbsent(t, payload, "catalog")
	assertJSONKeyAbsent(t, payload, "databaseName")
	assertJSONKeyAbsent(t, payload, "tableName")
	assertJSONKeyAbsent(t, payload, "timeField")
	assertJSONKeyAbsent(t, payload, "granularity")
	assertJSONKeyAbsent(t, payload, "timeBucketValue")
	assertJSONKeyAbsent(t, payload, "triggerType")
	assertJSONKeyAbsent(t, payload, "triggerTargetId")
	assertJSONKeyAbsent(t, payload, "triggerTargetName")
	assertJSONKeyAbsent(t, payload, "runId")
	assertJSONKeyAbsent(t, payload, "createdAt")
	assertJSONKeyAbsent(t, payload, "updatedAt")
	assertJSONKeyAbsent(t, payload, "database")
	assertJSONKeyAbsent(t, payload, "table")

	assertJSONFieldString(t, payload, "id", "evt-1")
	assertJSONFieldString(t, payload, "snapshotId", "1001")
	assertJSONFieldString(t, payload, "operation", "append")
	assertJSONFieldString(t, payload, "status", string(domain.BackfillSensorEventStatusTriggered))
	assertJSONFieldString(t, payload, "summary", "triggered")
	assertJSONFieldString(t, payload, "happenedAt", "2026-06-29 08:30:00")

	window, ok := payload["timeWindow"].(map[string]any)
	if !ok {
		t.Fatalf("timeWindow = %#v, want object", payload["timeWindow"])
	}
	assertJSONFieldString(t, window, "field", "biz_time")
	assertJSONFieldString(t, window, "granularity", string(domain.BackfillSensorGranularityDay))
	assertJSONFieldString(t, window, "value", "2026-06-29")
	assertJSONFieldString(t, window, "start", "2026-06-29 00:00:00")
	assertJSONFieldString(t, window, "end", "2026-06-30 00:00:00")

	triggerTarget, ok := payload["triggerTarget"].(map[string]any)
	if !ok {
		t.Fatalf("triggerTarget = %#v, want object", payload["triggerTarget"])
	}
	assertJSONFieldString(t, triggerTarget, "type", string(domain.BackfillSensorTriggerJob))
	assertJSONFieldString(t, triggerTarget, "id", "job-1")
	assertJSONFieldString(t, triggerTarget, "name", "Orders Daily")
}

func assertJSONKeyAbsent(t *testing.T, payload map[string]any, key string) {
	t.Helper()
	if _, exists := payload[key]; exists {
		t.Fatalf("payload[%q] exists, want omitted", key)
	}
}

func assertJSONFieldString(t *testing.T, payload map[string]any, key string, want string) {
	t.Helper()
	got, ok := payload[key].(string)
	if !ok {
		t.Fatalf("payload[%q] = %#v, want string", key, payload[key])
	}
	if got != want {
		t.Fatalf("payload[%q] = %q, want %q", key, got, want)
	}
}
