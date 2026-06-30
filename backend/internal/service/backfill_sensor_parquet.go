package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/parquet-go/parquet-go"

	"lakehouse-platform/backend/internal/domain"
)

const backfillSensorParquetReadBatchSize = 256

type backfillParquetMissingFieldError struct {
	Field string
}

func (e backfillParquetMissingFieldError) Error() string {
	return fmt.Sprintf("Parquet 数据文件缺少字段 %s", e.Field)
}

func isBackfillParquetMissingFieldError(err error) bool {
	var target backfillParquetMissingFieldError
	return errors.As(err, &target)
}

type backfillSensorS3ReaderAt struct {
	ctx      context.Context
	client   *s3.Client
	location s3ObjectLocation
	size     int64
}

func newBackfillSensorS3ReaderAt(ctx context.Context, client *s3.Client, objectURI string, fileSize int64) (*backfillSensorS3ReaderAt, error) {
	location, err := parseBackfillManifestURI(objectURI)
	if err != nil {
		return nil, err
	}
	size := fileSize
	if size <= 0 {
		head, err := client.HeadObject(ctx, &s3.HeadObjectInput{
			Bucket: aws.String(location.Bucket),
			Key:    aws.String(location.Key),
		})
		if err != nil {
			return nil, fmt.Errorf("读取 S3 对象元数据失败 (%s): %w", objectURI, err)
		}
		size = aws.ToInt64(head.ContentLength)
	}
	if size < 0 {
		return nil, fmt.Errorf("S3 对象大小不合法 (%s): %d", objectURI, size)
	}
	return &backfillSensorS3ReaderAt{
		ctx:      ctx,
		client:   client,
		location: location,
		size:     size,
	}, nil
}

func (r *backfillSensorS3ReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("读取偏移量不能为负数: %d", off)
	}
	if off >= r.size {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	end := off + int64(len(p)) - 1
	if end >= r.size {
		end = r.size - 1
	}
	response, err := r.client.GetObject(r.ctx, &s3.GetObjectInput{
		Bucket: aws.String(r.location.Bucket),
		Key:    aws.String(r.location.Key),
		Range:  aws.String(fmt.Sprintf("bytes=%d-%d", off, end)),
	})
	if err != nil {
		return 0, fmt.Errorf("按范围读取 S3 对象失败 (%s): %w", r.location.URI, err)
	}
	defer response.Body.Close()

	n, readErr := io.ReadFull(response.Body, p[:end-off+1])
	switch {
	case readErr == nil && end == off+int64(len(p))-1:
		return n, nil
	case readErr == nil:
		return n, io.EOF
	case readErr == io.ErrUnexpectedEOF || readErr == io.EOF:
		return n, io.EOF
	default:
		return n, fmt.Errorf("读取 S3 对象分片失败 (%s): %w", r.location.URI, readErr)
	}
}

func (r *backfillSensorS3ReaderAt) Size() int64 {
	return r.size
}

func readBackfillParquetDataFileBuckets(
	ctx context.Context,
	client *s3.Client,
	dataFile backfillManifestDataFile,
	timeField string,
	timeFieldType string,
	granularity domain.BackfillSensorGranularity,
	allowed map[string]struct{},
	alreadyMatched map[string]struct{},
) ([]string, error) {
	readerAt, err := newBackfillSensorS3ReaderAt(ctx, client, dataFile.Path, dataFile.FileSize)
	if err != nil {
		return nil, err
	}
	return readBackfillParquetTimeBuckets(readerAt, readerAt.Size(), timeField, timeFieldType, granularity, allowed, alreadyMatched)
}

func readBackfillParquetTimeBuckets(
	readerAt io.ReaderAt,
	size int64,
	timeField string,
	timeFieldType string,
	granularity domain.BackfillSensorGranularity,
	allowed map[string]struct{},
	alreadyMatched map[string]struct{},
) ([]string, error) {
	return readBackfillParquetBucketsFromReader(readerAt, size, timeField, timeFieldType, granularity, allowed, alreadyMatched)
}

func readBackfillParquetBucketsFromReader(
	readerAt io.ReaderAt,
	size int64,
	timeField string,
	timeFieldType string,
	granularity domain.BackfillSensorGranularity,
	allowed map[string]struct{},
	alreadyMatched map[string]struct{},
) ([]string, error) {
	if size <= 0 {
		return nil, fmt.Errorf("Parquet 文件大小不合法: %d", size)
	}
	projectedSchema, err := backfillProjectedParquetSchema(timeField, timeFieldType)
	if err != nil {
		return nil, err
	}
	file, err := parquet.OpenFile(readerAt, size)
	if err != nil {
		return nil, fmt.Errorf("打开 Parquet 文件失败: %w", err)
	}
	if _, ok := file.Schema().Lookup(timeField); !ok {
		return nil, backfillParquetMissingFieldError{Field: timeField}
	}
	reader := parquet.NewReader(file, projectedSchema)
	defer reader.Close()

	remaining := make(map[string]struct{}, len(allowed))
	for bucket := range allowed {
		if _, exists := alreadyMatched[bucket]; exists {
			continue
		}
		remaining[bucket] = struct{}{}
	}
	if len(remaining) == 0 {
		return nil, nil
	}

	rows := make([]parquet.Row, backfillSensorParquetReadBatchSize)
	matched := make(map[string]struct{}, len(remaining))
	for {
		n, err := reader.ReadRows(rows)
		if n > 0 {
			for i := 0; i < n; i++ {
				bucket, ok, err := backfillParquetRowBucket(rows[i], timeFieldType, granularity)
				if err != nil {
					return nil, err
				}
				if !ok {
					continue
				}
				if _, exists := remaining[bucket]; !exists {
					continue
				}
				matched[bucket] = struct{}{}
				delete(remaining, bucket)
				if len(remaining) == 0 {
					return sortedBucketKeys(matched), nil
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("读取 Parquet 行失败: %w", err)
		}
	}
	return sortedBucketKeys(matched), nil
}

func backfillProjectedParquetSchema(timeField string, timeFieldType string) (*parquet.Schema, error) {
	timeField = strings.TrimSpace(timeField)
	if timeField == "" {
		return nil, fmt.Errorf("业务时间字段不能为空")
	}
	node, err := backfillParquetTimeNode(timeFieldType)
	if err != nil {
		return nil, err
	}
	return parquet.NewSchema("backfill_sensor_projection", parquet.Group{
		timeField: parquet.Optional(node),
	}), nil
}

func backfillParquetTimeNode(timeFieldType string) (parquet.Node, error) {
	switch {
	case icebergTypeIsDate(timeFieldType):
		return parquet.Date(), nil
	case icebergTypeIsTimestampNS(timeFieldType):
		return parquet.Timestamp(parquet.Nanosecond), nil
	case icebergTypeIsTimestamp(timeFieldType):
		return parquet.Timestamp(parquet.Microsecond), nil
	default:
		return nil, fmt.Errorf("字段类型 %s 暂不支持读取 Parquet 业务时间列", timeFieldType)
	}
}

func backfillParquetRowBucket(row parquet.Row, timeFieldType string, granularity domain.BackfillSensorGranularity) (string, bool, error) {
	if len(row) == 0 || row[0].IsNull() {
		return "", false, nil
	}
	ts, ok, err := decodeBackfillParquetTimeValue(row[0], timeFieldType)
	if err != nil || !ok {
		return "", ok, err
	}
	return formatBackfillBucket(granularity, truncateBackfillTime(granularity, ts)), true, nil
}

func decodeBackfillParquetTimeValue(value parquet.Value, timeFieldType string) (time.Time, bool, error) {
	if value.IsNull() {
		return time.Time{}, false, nil
	}
	switch {
	case icebergTypeIsDate(timeFieldType):
		return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(value.Int32())), true, nil
	case icebergTypeIsTimestampNS(timeFieldType):
		return time.Unix(0, value.Int64()).UTC(), true, nil
	case icebergTypeIsTimestamp(timeFieldType):
		return time.UnixMicro(value.Int64()).UTC(), true, nil
	default:
		return time.Time{}, false, fmt.Errorf("字段类型 %s 暂不支持读取 Parquet 业务时间列", timeFieldType)
	}
}
