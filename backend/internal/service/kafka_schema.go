package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"

	"lakehouse-platform/backend/internal/domain"
)

const (
	kafkaSchemaSampleTimeout        = 8 * time.Second
	kafkaSchemaMaxPartitions        = 4
	kafkaSchemaMaxMessages          = 12
	kafkaSchemaMessagesPerPartition = 4
	kafkaSchemaMaxMessageBytes      = 64 * 1024
	kafkaSchemaMaxTotalBytes        = 256 * 1024
)

type KafkaSchemaResult struct {
	Fields      []domain.KafkaField `json:"fields"`
	SampleCount int                 `json:"sampleCount"`
}

func (s *SourceService) GetKafkaTableSchema(ctx context.Context, auth AuthContext, sourceID string, tableID string) (KafkaSchemaResult, error) {
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID)
	if err != nil {
		return KafkaSchemaResult{}, err
	}
	table, err := s.store.GetUsableTable(auth.CurrentTenantID, sourceID, tableID)
	if err != nil {
		return KafkaSchemaResult{}, err
	}
	if source.Type != domain.SourceTypeKafka {
		return KafkaSchemaResult{}, errors.New("仅 Kafka 数据源支持自动推断字段")
	}
	topic := strings.TrimSpace(table.TableName)
	if topic == "" {
		return emptyKafkaSchemaResult(), nil
	}
	sourceTopic := strings.TrimSpace(source.Topic)
	if sourceTopic != "" && sourceTopic != topic {
		return KafkaSchemaResult{}, errors.New("Kafka 数据源 Topic 与所选表 Topic 不一致")
	}
	return sampleKafkaTopicSchema(ctx, source, topic)
}

func emptyKafkaSchemaResult() KafkaSchemaResult {
	return KafkaSchemaResult{Fields: []domain.KafkaField{}, SampleCount: 0}
}

func kafkaSchemaSampleError() error {
	return errors.New("Kafka Topic 字段采样失败，请检查数据源连接配置后重试，或手动填写字段")
}

func sampleKafkaTopicSchema(parent context.Context, source domain.SourceInstance, topic string) (KafkaSchemaResult, error) {
	ctx, cancel := context.WithTimeout(parent, kafkaSchemaSampleTimeout)
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(kafkaSchemaSampleTimeout)
	}

	brokers, err := kafkaProbeBrokers(source)
	if err != nil {
		return KafkaSchemaResult{}, kafkaSchemaSampleError()
	}
	broker := brokers[0]
	dialer, err := kafkaProbeDialer(source, broker)
	if err != nil {
		return KafkaSchemaResult{}, kafkaSchemaSampleError()
	}

	metadataConn, err := dialer.DialContext(ctx, "tcp", broker)
	if err != nil {
		return KafkaSchemaResult{}, kafkaSchemaSampleError()
	}
	if err := metadataConn.SetDeadline(deadline); err != nil {
		_ = metadataConn.Close()
		return KafkaSchemaResult{}, kafkaSchemaSampleError()
	}
	// ReadPartitions() without a topic enumerates cluster metadata. Filtering
	// locally avoids asking the broker to create a topic that does not exist.
	partitions, err := metadataConn.ReadPartitions()
	_ = metadataConn.Close()
	if err != nil {
		return KafkaSchemaResult{}, kafkaSchemaSampleError()
	}

	topicPartitions := make([]kafka.Partition, 0, len(partitions))
	for _, partition := range partitions {
		if partition.Topic == topic {
			topicPartitions = append(topicPartitions, partition)
		}
	}
	if len(topicPartitions) == 0 {
		return emptyKafkaSchemaResult(), nil
	}
	sort.Slice(topicPartitions, func(i, j int) bool {
		return topicPartitions[i].ID < topicPartitions[j].ID
	})
	if len(topicPartitions) > kafkaSchemaMaxPartitions {
		topicPartitions = topicPartitions[:kafkaSchemaMaxPartitions]
	}

	messages := make([][]byte, 0, kafkaSchemaMaxMessages)
	totalBytes := 0
	for _, partition := range topicPartitions {
		if len(messages) >= kafkaSchemaMaxMessages || totalBytes >= kafkaSchemaMaxTotalBytes {
			break
		}
		remaining := kafkaSchemaMaxMessages - len(messages)
		limit := kafkaSchemaMessagesPerPartition
		if remaining < limit {
			limit = remaining
		}
		if limit <= 0 {
			break
		}
		partitionMessages, partitionBytes, readErr := readRecentKafkaPartitionMessages(
			ctx,
			deadline,
			dialer,
			broker,
			partition,
			limit,
			kafkaSchemaMaxTotalBytes-totalBytes,
		)
		if readErr != nil {
			return KafkaSchemaResult{}, kafkaSchemaSampleError()
		}
		messages = append(messages, partitionMessages...)
		totalBytes += partitionBytes
	}

	fields, sampleCount := inferKafkaJSONFields(messages)
	if fields == nil {
		fields = []domain.KafkaField{}
	}
	return KafkaSchemaResult{Fields: fields, SampleCount: sampleCount}, nil
}

func readRecentKafkaPartitionMessages(
	ctx context.Context,
	deadline time.Time,
	dialer *kafka.Dialer,
	broker string,
	partition kafka.Partition,
	limit int,
	byteBudget int,
) ([][]byte, int, error) {
	conn, err := dialer.DialPartition(ctx, "tcp", broker, partition)
	if err != nil {
		return nil, 0, err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, 0, err
	}

	first, last, err := conn.ReadOffsets()
	if err != nil {
		return nil, 0, err
	}
	if last <= first || byteBudget <= 0 {
		return nil, 0, nil
	}

	start := last - int64(limit)
	if start < first {
		start = first
	}
	if _, err := conn.Seek(start, kafka.SeekAbsolute); err != nil {
		return nil, 0, err
	}

	messages := make([][]byte, 0, limit)
	totalBytes := 0
	for len(messages) < limit && totalBytes < byteBudget {
		offset, _ := conn.Offset()
		if offset >= last {
			break
		}
		maxReadBytes := kafkaSchemaMaxMessageBytes
		if remaining := byteBudget - totalBytes; remaining < maxReadBytes {
			maxReadBytes = remaining
		}
		if maxReadBytes <= 0 {
			break
		}
		message, err := conn.ReadMessage(maxReadBytes)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, 0, err
		}
		value := message.Value
		if len(value) > kafkaSchemaMaxMessageBytes || totalBytes+len(value) > byteBudget {
			break
		}
		messages = append(messages, value)
		totalBytes += len(value)
	}
	return messages, totalBytes, nil
}

func inferKafkaJSONFields(messages [][]byte) ([]domain.KafkaField, int) {
	order := make([]string, 0)
	seen := make(map[string]bool)
	canonical := make(map[string]string)
	types := make(map[string]string)
	nullable := make(map[string]bool)
	present := make(map[string]int)
	sampleCount := 0

	for _, raw := range messages {
		if len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		sampleCount++
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		token, err := decoder.Token()
		if err != nil {
			return []domain.KafkaField{}, sampleCount
		}
		delim, ok := token.(json.Delim)
		if !ok || delim != '{' {
			return []domain.KafkaField{}, sampleCount
		}
		localSeen := make(map[string]bool)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return []domain.KafkaField{}, sampleCount
			}
			key, ok := keyToken.(string)
			if !ok || key == "" || key != strings.TrimSpace(key) {
				return []domain.KafkaField{}, sampleCount
			}
			if localSeen[key] {
				return []domain.KafkaField{}, sampleCount
			}
			localSeen[key] = true
			keyCanonical := strings.ToLower(key)
			if existing, exists := canonical[keyCanonical]; exists && existing != key {
				return []domain.KafkaField{}, sampleCount
			}
			if _, exists := canonical[keyCanonical]; !exists {
				canonical[keyCanonical] = key
			}
			var value any
			if err := decoder.Decode(&value); err != nil {
				return []domain.KafkaField{}, sampleCount
			}
			if !seen[key] {
				seen[key] = true
				order = append(order, key)
			}
			present[key]++
			dataType, isNull, supported := inferKafkaJSONValueType(value)
			if !supported {
				return []domain.KafkaField{}, sampleCount
			}
			if isNull {
				nullable[key] = true
				continue
			}
			if existing, exists := types[key]; exists {
				merged, mergeOK := mergeKafkaInferredType(existing, dataType)
				if !mergeOK {
					return []domain.KafkaField{}, sampleCount
				}
				types[key] = merged
			} else {
				types[key] = dataType
			}
		}
		if _, err := decoder.Token(); err != nil {
			return []domain.KafkaField{}, sampleCount
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			return []domain.KafkaField{}, sampleCount
		}
	}

	if sampleCount == 0 {
		return []domain.KafkaField{}, 0
	}
	fields := make([]domain.KafkaField, 0, len(order))
	for _, name := range order {
		dataType, ok := types[name]
		if !ok || dataType == "" {
			// A field that is always null cannot be safely typed.
			return []domain.KafkaField{}, sampleCount
		}
		isNullable := nullable[name] || present[name] < sampleCount
		fields = append(fields, domain.KafkaField{
			Name:     name,
			DataType: dataType,
			Nullable: isNullable,
		})
	}
	return fields, sampleCount
}

func inferKafkaJSONValueType(value any) (dataType string, isNull bool, supported bool) {
	switch typed := value.(type) {
	case nil:
		return "", true, true
	case bool:
		return "BOOLEAN", false, true
	case string:
		return "STRING", false, true
	case json.Number:
		text := typed.String()
		if !strings.ContainsAny(text, ".eE") {
			if _, err := strconv.ParseInt(text, 10, 64); err == nil {
				return "BIGINT", false, true
			}
			return "", false, false
		}
		if _, err := strconv.ParseFloat(text, 64); err == nil {
			return "DOUBLE", false, true
		}
		return "", false, false
	default:
		return "", false, false
	}
}

func mergeKafkaInferredType(existing string, next string) (string, bool) {
	if existing == next {
		return existing, true
	}
	if (existing == "BIGINT" && next == "DOUBLE") || (existing == "DOUBLE" && next == "BIGINT") {
		return "DOUBLE", true
	}
	return "", false
}
