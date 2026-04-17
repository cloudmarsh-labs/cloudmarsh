package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type SourceService struct {
	store *store.Repository
}

type UsableSource struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Type         domain.SourceType `json:"type"`
	DatabaseName string            `json:"databaseName"`
	Scope        string            `json:"scope"`
}

type UsableSourceTable struct {
	ID           string `json:"id"`
	SourceID     string `json:"sourceId"`
	DatabaseName string `json:"databaseName"`
	TableName    string `json:"tableName"`
	PrimaryKey   string `json:"primaryKey"`
	UpdateColumn string `json:"updateColumn"`
	Scope        string `json:"scope"`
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

func (s *SourceService) List(auth AuthContext) ([]domain.SourceInstance, error) {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return nil, errors.New("权限不足，仅超级管理员可管理数据源")
	}
	return s.store.ListSources(auth.CurrentTenantID)
}

func (s *SourceService) ListUsable(auth AuthContext) ([]UsableSource, error) {
	sources, err := s.store.ListUsableSources(auth.CurrentTenantID)
	if err != nil {
		return nil, err
	}

	result := make([]UsableSource, 0, len(sources))
	for _, source := range sources {
		scope := "当前租户"
		if source.ResourceScope == domain.ResourceScopePlatformInternal {
			scope = "平台托管"
		}
		result = append(result, UsableSource{
			ID:           source.ID,
			Name:         source.Name,
			Type:         source.Type,
			DatabaseName: source.DatabaseName,
			Scope:        scope,
		})
	}
	return result, nil
}

func (s *SourceService) Create(auth AuthContext, input CreateSourceInput) (domain.SourceInstance, error) {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return domain.SourceInstance{}, errors.New("权限不足，仅超级管理员可管理数据源")
	}
	now := time.Now()
	tenantID, scope := auth.TenantScope()
	source := domain.SourceInstance{
		ID:            store.NewID("src"),
		TenantID:      tenantID,
		ResourceScope: scope,
		CreatedBy:     auth.User.ID,
		Name:          input.Name,
		Type:          input.Type,
		Protocol:      normalizeSourceProtocol(input.Type, input.Protocol),
		Host:          input.Host,
		Port:          input.Port,
		DatabaseName:  input.DatabaseName,
		Username:      input.Username,
		Password:      input.Password,
		Status:        "draft",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	return s.store.CreateSource(source)
}

func (s *SourceService) Update(auth AuthContext, id string, input UpdateSourceInput) (domain.SourceInstance, error) {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return domain.SourceInstance{}, errors.New("权限不足，仅超级管理员可管理数据源")
	}
	source, err := s.store.GetSource(auth.CurrentTenantID, id)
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
	source.UpdatedAt = time.Now()

	return source, s.store.UpdateSource(source)
}

func (s *SourceService) Test(auth AuthContext, id string) (domain.SourceInstance, error) {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return domain.SourceInstance{}, errors.New("权限不足，仅超级管理员可管理数据源")
	}
	source, err := s.store.GetSource(auth.CurrentTenantID, id)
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
	source.UpdatedAt = now
	return source, s.store.UpdateSource(source)
}

func (s *SourceService) Discover(auth AuthContext, id string) ([]domain.SourceTable, error) {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return nil, errors.New("权限不足，仅超级管理员可管理数据源")
	}
	source, err := s.store.GetSource(auth.CurrentTenantID, id)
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
	source.UpdatedAt = now
	if err := s.store.UpdateSource(source); err != nil {
		return nil, err
	}

	for i := range tables {
		tables[i].SourceID = source.ID
		tables[i].TenantID = source.TenantID
		tables[i].ResourceScope = source.ResourceScope
		tables[i].CreatedBy = auth.User.ID
		tables[i].UpdatedAt = now
		if tables[i].CreatedAt.IsZero() {
			tables[i].CreatedAt = now
		}
		if tables[i].LastDiscoveredAt.IsZero() {
			tables[i].LastDiscoveredAt = now
		}
	}

	return tables, s.store.UpsertTables(id, tables)
}

func (s *SourceService) ListTables(auth AuthContext, id string) ([]domain.SourceTable, error) {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return nil, errors.New("权限不足，仅超级管理员可管理数据源")
	}
	if _, err := s.store.GetSource(auth.CurrentTenantID, id); err != nil {
		return nil, err
	}
	return s.store.ListTables(auth.CurrentTenantID, id)
}

func (s *SourceService) ListUsableTables(auth AuthContext, sourceID string) ([]UsableSourceTable, error) {
	if _, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID); err != nil {
		return nil, err
	}

	tables, err := s.store.ListUsableTables(auth.CurrentTenantID, sourceID)
	if err != nil {
		return nil, err
	}

	result := make([]UsableSourceTable, 0, len(tables))
	for _, table := range tables {
		scope := "当前租户"
		if table.ResourceScope == domain.ResourceScopePlatformInternal {
			scope = "平台托管"
		}
		result = append(result, UsableSourceTable{
			ID:           table.ID,
			SourceID:     table.SourceID,
			DatabaseName: table.DatabaseName,
			TableName:    table.TableName,
			PrimaryKey:   table.PrimaryKey,
			UpdateColumn: table.UpdateColumn,
			Scope:        scope,
		})
	}
	return result, nil
}

func (s *SourceService) Delete(auth AuthContext, id string) error {
	if auth.GlobalRole != domain.GlobalRoleSuperAdmin {
		return errors.New("权限不足，仅超级管理员可管理数据源")
	}
	if _, err := s.store.GetSource(auth.CurrentTenantID, id); err != nil {
		return err
	}

	jobCount, err := s.store.SourceJobCount(auth.CurrentTenantID, id)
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
