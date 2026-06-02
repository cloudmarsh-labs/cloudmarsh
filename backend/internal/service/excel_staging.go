package service

import (
	"context"
	"fmt"
	"path"
	"strings"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

const (
	excelStagingFormatParquet   = "parquet"
	excelStagingObjectPlainFile = "data-plain-v1.parquet"
)

type s3ObjectLocation struct {
	Bucket string
	Key    string
	URI    string
}

func stageExcelSheetData(ctx context.Context, cfg config.Config, tenantID string, sourceID string, tableID string, columns []domain.SourceColumn, rows [][]string) (string, error) {
	object, err := excelStagingObjectLocation(cfg, tenantID, sourceID, tableID)
	if err != nil {
		return "", err
	}
	data, err := buildExcelParquet(columns, rows)
	if err != nil {
		return "", err
	}
	if err := uploadExcelParquetToS3(ctx, cfg, object.Bucket, object.Key, data); err != nil {
		return "", err
	}
	return object.URI, nil
}

func excelStagingObjectLocation(cfg config.Config, tenantID string, sourceID string, tableID string) (s3ObjectLocation, error) {
	root, err := parseS3URI(cfg.ExcelStagingRoot)
	if err != nil {
		return s3ObjectLocation{}, fmt.Errorf("Excel staging root 配置不正确: %w", err)
	}
	key := path.Join(root.Key, safeObjectPathPart(tenantID), safeObjectPathPart(sourceID), safeObjectPathPart(tableID), excelStagingObjectPlainFile)
	return s3ObjectLocation{
		Bucket: root.Bucket,
		Key:    key,
		URI:    "s3://" + root.Bucket + "/" + key,
	}, nil
}

func parseS3URI(uri string) (s3ObjectLocation, error) {
	trimmed := strings.TrimSpace(uri)
	if !strings.HasPrefix(trimmed, "s3://") {
		return s3ObjectLocation{}, fmt.Errorf("必须以 s3:// 开头")
	}
	withoutScheme := strings.TrimPrefix(trimmed, "s3://")
	bucket, key, _ := strings.Cut(withoutScheme, "/")
	bucket = strings.TrimSpace(bucket)
	key = strings.Trim(key, "/")
	if bucket == "" {
		return s3ObjectLocation{}, fmt.Errorf("缺少 bucket")
	}
	return s3ObjectLocation{Bucket: bucket, Key: key, URI: "s3://" + bucket + "/" + key}, nil
}

func safeObjectPathPart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	var builder strings.Builder
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z':
			builder.WriteRune(char)
		case char >= 'A' && char <= 'Z':
			builder.WriteRune(char)
		case char >= '0' && char <= '9':
			builder.WriteRune(char)
		case char == '-', char == '_':
			builder.WriteRune(char)
		default:
			builder.WriteByte('_')
		}
	}
	result := strings.Trim(builder.String(), "_")
	if result == "" {
		return "unknown"
	}
	return result
}
