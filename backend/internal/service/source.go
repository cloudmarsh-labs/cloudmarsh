package service

import (
	"context"
	"fmt"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type SourceService struct {
	store *store.Repository
}

type CreateSourceInput struct {
	Name         string            `json:"name"`
	Type         domain.SourceType `json:"type"`
	Protocol     string            `json:"protocol"`
	Host         string            `json:"host"`
	Port         int               `json:"port"`
	DatabaseName string            `json:"databaseName"`
	Username     string            `json:"username"`
	Password     string            `json:"password"`
}

type UpdateSourceInput struct {
	Name         string            `json:"name"`
	Type         domain.SourceType `json:"type"`
	Protocol     string            `json:"protocol"`
	Host         string            `json:"host"`
	Port         int               `json:"port"`
	DatabaseName string            `json:"databaseName"`
	Username     string            `json:"username"`
	Password     string            `json:"password"`
}

func NewSourceService(store *store.Repository) *SourceService {
	return &SourceService{store: store}
}

func (s *SourceService) List() ([]domain.SourceInstance, error) {
	return s.store.ListSources()
}

func (s *SourceService) Create(input CreateSourceInput) (domain.SourceInstance, error) {
	now := time.Now()
	source := domain.SourceInstance{
		ID:           store.NewID("src"),
		Name:         input.Name,
		Type:         input.Type,
		Protocol:     normalizeSourceProtocol(input.Type, input.Protocol),
		Host:         input.Host,
		Port:         input.Port,
		DatabaseName: input.DatabaseName,
		Username:     input.Username,
		Password:     input.Password,
		Status:       "draft",
		CreatedAt:    now,
	}
	return s.store.CreateSource(source)
}

func (s *SourceService) Update(id string, input UpdateSourceInput) (domain.SourceInstance, error) {
	source, err := s.store.GetSource(id)
	if err != nil {
		return domain.SourceInstance{}, err
	}

	source.Name = input.Name
	source.Type = input.Type
	source.Protocol = normalizeSourceProtocol(input.Type, input.Protocol)
	source.Host = input.Host
	source.Port = input.Port
	source.DatabaseName = input.DatabaseName
	source.Username = input.Username
	if input.Password != "" {
		source.Password = input.Password
	}
	source.Status = "draft"
	source.LastTestedAt = nil

	return source, s.store.UpdateSource(source)
}

func (s *SourceService) Test(id string) (domain.SourceInstance, error) {
	source, err := s.store.GetSource(id)
	if err != nil {
		return domain.SourceInstance{}, err
	}

	probe, err := newSourceProbe(source)
	if err != nil {
		return domain.SourceInstance{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := probe.Ping(ctx); err != nil {
		return domain.SourceInstance{}, err
	}

	now := time.Now()
	source.Status = "ready"
	source.LastTestedAt = &now
	return source, s.store.UpdateSource(source)
}

func (s *SourceService) Discover(id string) ([]domain.SourceTable, error) {
	source, err := s.store.GetSource(id)
	if err != nil {
		return nil, err
	}

	probe, err := newSourceProbe(source)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tables, err := probe.Discover(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	source.Status = "ready"
	source.LastTestedAt = &now
	if err := s.store.UpdateSource(source); err != nil {
		return nil, err
	}

	return tables, s.store.UpsertTables(id, tables)
}

func (s *SourceService) ListTables(id string) ([]domain.SourceTable, error) {
	return s.store.ListTables(id)
}

func (s *SourceService) Delete(id string) error {
	if _, err := s.store.GetSource(id); err != nil {
		return err
	}

	jobCount, err := s.store.SourceJobCount(id)
	if err != nil {
		return err
	}
	if jobCount > 0 {
		return fmt.Errorf("source has %d sync job(s); remove related jobs before deleting", jobCount)
	}

	return s.store.DeleteSource(id)
}

func normalizeSourceProtocol(sourceType domain.SourceType, protocol string) string {
	if sourceType != domain.SourceTypeClickHouse {
		return ""
	}

	switch domain.ClickHouseProtocol(protocol) {
	case domain.ClickHouseProtocolHTTP:
		return string(domain.ClickHouseProtocolHTTP)
	case domain.ClickHouseProtocolNative:
		return string(domain.ClickHouseProtocolNative)
	default:
		return ""
	}
}
