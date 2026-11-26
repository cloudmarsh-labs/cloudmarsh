package service

import (
	"context"
	"fmt"
	"time"

	mongodbconnector "lakehouse-platform/backend/internal/connectors/mongodb"
	"lakehouse-platform/backend/internal/domain"
)

type sourceProbe interface {
	Ping(context.Context) error
	DiscoverDatabases(context.Context) ([]string, error)
	Discover(context.Context) ([]domain.SourceTable, error)
}

type mysqlSourceProbe struct {
	source              domain.SourceInstance
	defaultDatabaseName string
}

type clickHouseSourceProbe struct {
	source              domain.SourceInstance
	defaultDatabaseName string
}

type postgreSQLSourceProbe struct {
	source              domain.SourceInstance
	defaultDatabaseName string
}

type noDeadlineContext struct {
	context.Context
}

func (c noDeadlineContext) Deadline() (time.Time, bool) {
	return time.Time{}, false
}

func newSourceProbe(source domain.SourceInstance) (sourceProbe, error) {
	return newSourceProbeWithDefault(source, source.DatabaseName)
}

func newSourceProbeWithDefault(source domain.SourceInstance, defaultDatabaseName string) (sourceProbe, error) {
	switch source.Type {
	case domain.SourceTypeMySQL, domain.SourceTypeDoris:
		return mysqlSourceProbe{source: source, defaultDatabaseName: defaultDatabaseName}, nil
	case domain.SourceTypePostgreSQL:
		return postgreSQLSourceProbe{source: source, defaultDatabaseName: defaultDatabaseName}, nil
	case domain.SourceTypeKafka:
		return kafkaSourceProbe{source: source, defaultDatabaseName: defaultDatabaseName}, nil
	case domain.SourceTypeClickHouse:
		return clickHouseSourceProbe{source: source, defaultDatabaseName: defaultDatabaseName}, nil
	case domain.SourceTypeMongoDB:
		return mongodbconnector.NewProbe(source), nil
	case domain.SourceTypePaimon:
		return nil, fmt.Errorf("Paimon 数据源暂不支持通过表单连接测试和探表，请按现有 Paimon 目录配置接入")
	default:
		return nil, fmt.Errorf("unsupported source type: %s", source.Type)
	}
}
