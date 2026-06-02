package service

import (
	"bytes"
	"testing"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/format"

	"lakehouse-platform/backend/internal/domain"
)

func TestBuildExcelParquetNormalizesRowsAsStringColumns(t *testing.T) {
	columns := []domain.SourceColumn{
		{Name: "id", DataType: "BIGINT"},
		{Name: "created_at", DataType: "TIMESTAMP(3)"},
		{Name: "active", DataType: "BOOLEAN"},
		{Name: "score", DataType: "DOUBLE"},
		{Name: "name", DataType: "STRING"},
	}
	data, err := buildExcelParquet(columns, [][]string{
		{"1", "2024/01/02 03:04:05", "是", "98.5", " Alice "},
		{"bad", "bad-time", "maybe", "bad-score", ""},
	})
	if err != nil {
		t.Fatalf("buildExcelParquet() error = %v", err)
	}

	reader := bytes.NewReader(data)
	rows, err := parquet.Read[any](reader, reader.Size())
	if err != nil {
		t.Fatalf("read parquet error = %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows len = %d, want 2", len(rows))
	}

	first, ok := rows[0].(map[string]any)
	if !ok {
		t.Fatalf("first row type = %T, want map[string]any", rows[0])
	}
	if first["id"] != "1" || first["created_at"] != "2024-01-02 03:04:05" || first["active"] != "TRUE" || first["score"] != "98.5" || first["name"] != "Alice" {
		t.Fatalf("first row not normalized as expected: %#v", first)
	}

	second, ok := rows[1].(map[string]any)
	if !ok {
		t.Fatalf("second row type = %T, want map[string]any", rows[1])
	}
	if second["id"] != nil || second["created_at"] != nil || second["active"] != nil || second["score"] != nil || second["name"] != nil {
		t.Fatalf("invalid or empty values should be null: %#v", second)
	}
}

func TestBuildExcelParquetUsesFlinkCompatibleStringEncoding(t *testing.T) {
	columns := []domain.SourceColumn{
		{Name: "id", DataType: "BIGINT"},
		{Name: "name", DataType: "STRING"},
	}
	data, err := buildExcelParquet(columns, [][]string{
		{"1", "Alice"},
		{"2", "Bob"},
	})
	if err != nil {
		t.Fatalf("buildExcelParquet() error = %v", err)
	}

	file, err := parquet.OpenFile(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open parquet error = %v", err)
	}

	for _, rowGroup := range file.Metadata().RowGroups {
		for _, column := range rowGroup.Columns {
			for _, encoding := range column.MetaData.Encoding {
				if encoding == format.DeltaLengthByteArray {
					t.Fatalf("column %v uses %s, which Flink 1.20 vectorized parquet reader does not support", column.MetaData.PathInSchema, encoding)
				}
			}
		}
	}
}
