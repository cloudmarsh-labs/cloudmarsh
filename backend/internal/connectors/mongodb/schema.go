package mongodb

import (
	"context"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"lakehouse-platform/backend/internal/domain"
)

type inferredColumn struct {
	name     string
	dataType string
	nullable bool
}

func discoverCollectionColumns(ctx context.Context, collection *mongo.Collection) ([]domain.SourceColumn, error) {
	cursor, err := collection.Find(ctx, bson.D{}, options.Find().SetLimit(sampleDocumentLimit))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	columns := []inferredColumn{
		{name: "_id", dataType: "objectid", nullable: false},
	}
	positions := map[string]int{"_id": 0}

	for cursor.Next(ctx) {
		var document bson.D
		if err := cursor.Decode(&document); err != nil {
			return nil, err
		}
		for _, element := range document {
			name := strings.TrimSpace(element.Key)
			if name == "" || name == "_id" {
				continue
			}
			dataType, nullable := inferBSONType(element.Value)
			position, exists := positions[name]
			if !exists {
				positions[name] = len(columns)
				columns = append(columns, inferredColumn{
					name:     name,
					dataType: dataType,
					nullable: nullable,
				})
				continue
			}
			columns[position].dataType = mergeMongoTypes(columns[position].dataType, dataType)
			columns[position].nullable = columns[position].nullable || nullable
		}
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}

	result := make([]domain.SourceColumn, 0, len(columns))
	for _, column := range columns {
		result = append(result, domain.SourceColumn{
			Name:         column.name,
			DataType:     column.dataType,
			Nullable:     column.nullable,
			IsPrimaryKey: column.name == "_id",
		})
	}
	return result, nil
}

func inferBSONType(value any) (string, bool) {
	switch value.(type) {
	case nil:
		return "string", true
	case primitive.ObjectID:
		return "objectid", false
	case string:
		return "string", false
	case bool:
		return "bool", false
	case int32:
		return "int", false
	case int64:
		return "bigint", false
	case float32, float64:
		return "double", false
	case primitive.Decimal128:
		return "decimal(38,18)", false
	case primitive.DateTime:
		return "datetime", false
	case primitive.Timestamp:
		return "timestamp", false
	case primitive.Binary:
		return "bytes", false
	case primitive.A, []any:
		return "array", false
	case primitive.D, primitive.M:
		return "document", false
	default:
		return "string", false
	}
}

func mergeMongoTypes(left, right string) string {
	left = strings.ToLower(strings.TrimSpace(left))
	right = strings.ToLower(strings.TrimSpace(right))
	if left == "" {
		return right
	}
	if right == "" || left == right {
		return left
	}
	if isMongoNumericType(left) && isMongoNumericType(right) {
		if left == "double" || right == "double" {
			return "double"
		}
		if left == "decimal(38,18)" || right == "decimal(38,18)" {
			return "decimal(38,18)"
		}
		if left == "bigint" || right == "bigint" {
			return "bigint"
		}
		return "int"
	}
	return "string"
}

func isMongoNumericType(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "int", "bigint", "double", "decimal(38,18)":
		return true
	default:
		return false
	}
}

func detectMongoUpdateColumn(columns []domain.SourceColumn) string {
	preferredNames := []string{
		"updated_at",
		"update_time",
		"updated_time",
		"modify_time",
		"modified_at",
		"modified_time",
		"gmt_modified",
		"last_modified",
		"event_time",
		"ts",
	}
	for _, preferred := range preferredNames {
		for _, column := range columns {
			if strings.EqualFold(column.Name, preferred) {
				return column.Name
			}
		}
	}
	return ""
}
