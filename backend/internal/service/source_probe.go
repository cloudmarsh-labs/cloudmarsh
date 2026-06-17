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
	Discover(context.Context) ([]domain.SourceTable, error)
}

type mysqlSourceProbe struct {
	source domain.SourceInstance
}

type clickHouseSourceProbe struct {
	source domain.SourceInstance
}

type noDeadlineContext struct {
	context.Context
}

func (c noDeadlineContext) Deadline() (time.Time, bool) {
	return time.Time{}, false
}

func newSourceProbe(source domain.SourceInstance) (sourceProbe, error) {
	switch source.Type {
	case domain.SourceTypeMySQL:
		return mysqlSourceProbe{source: source}, nil
	case domain.SourceTypeClickHouse:
		return clickHouseSourceProbe{source: source}, nil
	case domain.SourceTypeMongoDB:
		return mongodbconnector.NewProbe(source), nil
	default:
		return nil, fmt.Errorf("unsupported source type: %s", source.Type)
	}
}
