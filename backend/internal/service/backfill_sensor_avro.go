package service

import (
	"bufio"
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/linkedin/goavro/v2"
)

func visitBackfillAvroOCFRecords(
	ctx context.Context,
	client *s3.Client,
	objectURI string,
	visit func(map[string]any) error,
) error {
	location, err := parseBackfillManifestURI(objectURI)
	if err != nil {
		return err
	}
	response, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(location.Bucket),
		Key:    aws.String(location.Key),
	})
	if err != nil {
		return fmt.Errorf("读取 S3 对象失败 (%s): %w", objectURI, err)
	}
	defer response.Body.Close()

	reader, err := goavro.NewOCFReader(bufio.NewReader(response.Body))
	if err != nil {
		return fmt.Errorf("读取 Avro OCF 失败 (%s): %w", objectURI, err)
	}
	for reader.Scan() {
		datum, err := reader.Read()
		if err != nil {
			return fmt.Errorf("解析 Avro 记录失败 (%s): %w", objectURI, err)
		}
		record := avroRecord(datum)
		if len(record) == 0 {
			return fmt.Errorf("Avro 记录格式异常 (%s)", objectURI)
		}
		if err := visit(record); err != nil {
			return err
		}
	}
	if err := reader.Err(); err != nil {
		return fmt.Errorf("读取 Avro 结束失败 (%s): %w", objectURI, err)
	}
	return nil
}
