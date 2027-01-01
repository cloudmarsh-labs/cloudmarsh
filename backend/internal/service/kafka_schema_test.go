package service

import (
	"reflect"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestInferKafkaJSONFieldsBasicTypesAndStableOrder(t *testing.T) {
	fields, sampleCount := inferKafkaJSONFields([][]byte{
		[]byte(`{"b":2,"id":1,"amount":2.5,"active":true,"name":"alice"}`),
	})
	want := []domain.KafkaField{
		{Name: "b", DataType: "BIGINT", Nullable: false},
		{Name: "id", DataType: "BIGINT", Nullable: false},
		{Name: "amount", DataType: "DOUBLE", Nullable: false},
		{Name: "active", DataType: "BOOLEAN", Nullable: false},
		{Name: "name", DataType: "STRING", Nullable: false},
	}
	if sampleCount != 1 {
		t.Fatalf("sampleCount = %d, want 1", sampleCount)
	}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %#v, want %#v", fields, want)
	}
}

func TestInferKafkaJSONFieldsMissingAndNullAreNullable(t *testing.T) {
	fields, sampleCount := inferKafkaJSONFields([][]byte{
		[]byte(`{"id":1,"note":null,"extra":"x"}`),
		[]byte(`{"id":2,"note":"ok"}`),
	})
	want := []domain.KafkaField{
		{Name: "id", DataType: "BIGINT", Nullable: false},
		{Name: "note", DataType: "STRING", Nullable: true},
		{Name: "extra", DataType: "STRING", Nullable: true},
	}
	if sampleCount != 2 {
		t.Fatalf("sampleCount = %d, want 2", sampleCount)
	}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %#v, want %#v", fields, want)
	}
}

func TestInferKafkaJSONFieldsSkipsEmptyMessages(t *testing.T) {
	fields, sampleCount := inferKafkaJSONFields([][]byte{
		nil,
		[]byte("   \n\t"),
		[]byte(`{"id":1}`),
		[]byte(""),
	})
	want := []domain.KafkaField{{Name: "id", DataType: "BIGINT", Nullable: false}}
	if sampleCount != 1 || !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields/sampleCount = %#v/%d, want %#v/1", fields, sampleCount, want)
	}
}

func TestInferKafkaJSONFieldsEmptyInputReturnsNonNilEmpty(t *testing.T) {
	fields, sampleCount := inferKafkaJSONFields(nil)
	if fields == nil || len(fields) != 0 || sampleCount != 0 {
		t.Fatalf("fields/sampleCount = %#v/%d, want non-nil empty/0", fields, sampleCount)
	}

	fields, sampleCount = inferKafkaJSONFields([][]byte{nil, []byte("  ")})
	if fields == nil || len(fields) != 0 || sampleCount != 0 {
		t.Fatalf("fields/sampleCount = %#v/%d, want non-nil empty/0", fields, sampleCount)
	}
}

func TestInferKafkaJSONFieldsEmptyObject(t *testing.T) {
	fields, sampleCount := inferKafkaJSONFields([][]byte{[]byte(`{}`)})
	if fields == nil || len(fields) != 0 || sampleCount != 1 {
		t.Fatalf("fields/sampleCount = %#v/%d, want non-nil empty/1", fields, sampleCount)
	}
}

func TestInferKafkaJSONFieldsNumericWidening(t *testing.T) {
	fields, _ := inferKafkaJSONFields([][]byte{
		[]byte(`{"amount":1}`),
		[]byte(`{"amount":1.5}`),
	})
	want := []domain.KafkaField{{Name: "amount", DataType: "DOUBLE", Nullable: false}}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %#v, want %#v", fields, want)
	}
}

func TestInferKafkaJSONFieldsRejectsUnsafeInputs(t *testing.T) {
	tests := []struct {
		name     string
		messages [][]byte
	}{
		{name: "type conflict", messages: [][]byte{[]byte(`{"id":1}`), []byte(`{"id":"one"}`)}},
		{name: "boolean number conflict", messages: [][]byte{[]byte(`{"flag":true}`), []byte(`{"flag":1}`)}},
		{name: "nested object", messages: [][]byte{[]byte(`{"payload":{"id":1}}`)}},
		{name: "nested array", messages: [][]byte{[]byte(`{"tags":["a"]}`)}},
		{name: "oversized integer", messages: [][]byte{[]byte(`{"id":999999999999999999999999999}`)}},
		{name: "all null field", messages: [][]byte{[]byte(`{"id":null}`), []byte(`{"id":null}`)}},
		{name: "invalid json", messages: [][]byte{[]byte(`{"id":1}`), []byte(`{"id":`)}},
		{name: "non object array", messages: [][]byte{[]byte(`[{"id":1}]`)}},
		{name: "non object scalar", messages: [][]byte{[]byte(`"text"`)}},
		{name: "json null", messages: [][]byte{[]byte(`null`)}},
		{name: "duplicate key in object", messages: [][]byte{[]byte(`{"id":1,"id":2}`)}},
		{name: "leading whitespace key", messages: [][]byte{[]byte(`{" id":1}`)}},
		{name: "trailing whitespace key", messages: [][]byte{[]byte(`{"id ":1}`)}},
		{name: "case collision across messages", messages: [][]byte{[]byte(`{"id":1}`), []byte(`{"ID":2}`)}},
		{name: "case collision in one object", messages: [][]byte{[]byte(`{"id":1,"ID":2}`)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields, sampleCount := inferKafkaJSONFields(tt.messages)
			if fields == nil || len(fields) != 0 {
				t.Fatalf("fields = %#v, want non-nil empty", fields)
			}
			if sampleCount == 0 {
				t.Fatalf("sampleCount = 0, want positive")
			}
		})
	}
}
