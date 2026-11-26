package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type SourceService struct {
	store *store.Repository
	cfg   config.Config
}

type UsableSource struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Type               domain.SourceType `json:"type"`
	DatabaseName       string            `json:"databaseName"`
	StreamLoadHTTPPort int               `json:"streamLoadHttpPort,omitempty"`
	Databases          []string          `json:"databases,omitempty"`
	Scope              string            `json:"scope"`
}

type UsableSourceTable struct {
	ID           string `json:"id"`
	DatabaseName string `json:"databaseName"`
	TableName    string `json:"tableName"`
	PrimaryKey   string `json:"primaryKey"`
	UpdateColumn string `json:"updateColumn"`
}

type UsableSourceTableDetail struct {
	ID           string                `json:"id"`
	SourceID     string                `json:"sourceId"`
	DatabaseName string                `json:"databaseName"`
	TableName    string                `json:"tableName"`
	PrimaryKey   string                `json:"primaryKey"`
	UpdateColumn string                `json:"updateColumn"`
	Columns      []domain.SourceColumn `json:"columns"`
	Scope        string                `json:"scope"`
}

type CreateSourceInput struct {
	Name               string            `json:"name"`
	Type               domain.SourceType `json:"type"`
	Protocol           string            `json:"protocol"`
	Host               string            `json:"host"`
	Port               int               `json:"port"`
	StreamLoadHTTPPort int               `json:"streamLoadHttpPort"`
	DatabaseName       string            `json:"databaseName"`
	Username           string            `json:"username"`
	Password           string            `json:"password"`
	ConnectionURI      string            `json:"connectionUri"`
	Brokers            string            `json:"brokers"`
	Topic              string            `json:"topic"`
	ConsumerGroup      string            `json:"consumerGroup"`
	SecurityProtocol   string            `json:"securityProtocol"`
	ConnectionOptions  string            `json:"connectionOptions"`
}

type UpdateSourceInput struct {
	Name               string            `json:"name"`
	Type               domain.SourceType `json:"type"`
	Protocol           string            `json:"protocol"`
	Host               string            `json:"host"`
	Port               int               `json:"port"`
	StreamLoadHTTPPort int               `json:"streamLoadHttpPort"`
	DatabaseName       string            `json:"databaseName"`
	Username           string            `json:"username"`
	Password           string            `json:"password"`
	ConnectionURI      string            `json:"connectionUri"`
	Brokers            string            `json:"brokers"`
	Topic              string            `json:"topic"`
	ConsumerGroup      string            `json:"consumerGroup"`
	SecurityProtocol   string            `json:"securityProtocol"`
	ConnectionOptions  string            `json:"connectionOptions"`
}

type DiscoverSourceInput struct {
	DatabaseNames []string `json:"databaseNames"`
}

type DiscoverSourceResult struct {
	DiscoveredCount int `json:"discoveredCount"`
}

type SourceTablePage struct {
	Items         []domain.SourceTable `json:"items"`
	Total         int64                `json:"total"`
	Page          int                  `json:"page"`
	PageSize      int                  `json:"pageSize"`
	DatabaseNames []string             `json:"databaseNames"`
}

type SourceTablePageFilter struct {
	Query    string
	Database string
}

func NewSourceService(store *store.Repository, cfg config.Config) *SourceService {
	return &SourceService{store: store, cfg: cfg}
}

func (s *SourceService) List(auth AuthContext) ([]domain.SourceInstance, error) {
	if !canManageSources(auth) {
		return nil, sourceManagePermissionError()
	}
	sources, err := s.store.ListSources(auth.CurrentTenantID)
	if err != nil {
		return nil, err
	}
	return s.attachSourceDatabases(auth, sources)
}

func (s *SourceService) Get(auth AuthContext, id string) (domain.SourceInstance, error) {
	if !canManageSources(auth) {
		return domain.SourceInstance{}, sourceManagePermissionError()
	}
	source, err := s.store.GetSource(auth.CurrentTenantID, id)
	if err != nil {
		return domain.SourceInstance{}, err
	}
	sources, err := s.attachSourceDatabases(auth, []domain.SourceInstance{source})
	if err != nil {
		return domain.SourceInstance{}, err
	}
	if len(sources) == 0 {
		return source, nil
	}
	return sources[0], nil
}

func normalizeDorisStreamLoadHTTPPort(port int) (int, error) {
	if port == 0 {
		return 8030, nil
	}
	if port < 1 || port > 65535 {
		return 0, errors.New("Doris FE HTTP 端口必须在 1 到 65535 之间")
	}
	return port, nil
}

func normalizeSourceStreamLoadHTTPPort(sourceType domain.SourceType, port int) (int, error) {
	if sourceType != domain.SourceTypeDoris {
		return 0, nil
	}
	return normalizeDorisStreamLoadHTTPPort(port)
}

func (s *SourceService) ListUsable(auth AuthContext) ([]UsableSource, error) {
	sources, err := s.store.ListUsableSources(auth.CurrentTenantID)
	if err != nil {
		return nil, err
	}
	sources, err = s.attachSourceDatabases(auth, sources)
	if err != nil {
		return nil, err
	}

	result := make([]UsableSource, 0, len(sources))
	sourceDatabases := sourceDatabaseMap(sources)
	for _, source := range sources {
		scope := "当前租户"
		if source.ResourceScope == domain.ResourceScopePlatformInternal {
			scope = "平台托管"
		}
		result = append(result, UsableSource{
			ID:                 source.ID,
			Name:               source.Name,
			Type:               source.Type,
			DatabaseName:       source.DatabaseName,
			StreamLoadHTTPPort: source.StreamLoadHTTPPort,
			Databases:          sourceDatabases[source.ID],
			Scope:              scope,
		})
	}
	return result, nil
}

func (s *SourceService) Create(auth AuthContext, input CreateSourceInput) (domain.SourceInstance, error) {
	if !canManageSources(auth) {
		return domain.SourceInstance{}, sourceManagePermissionError()
	}
	if input.Type == domain.SourceTypeExcel {
		return domain.SourceInstance{}, errors.New("Excel 数据源请使用上传入口创建")
	}
	if input.Type == domain.SourceTypePaimon {
		return domain.SourceInstance{}, errors.New("Paimon 数据源请按现有 Paimon 目录配置接入")
	}
	var err error
	input, err = normalizeCreateSourceInput(input)
	if err != nil {
		return domain.SourceInstance{}, err
	}
	now := time.Now()
	tenantID, scope := auth.TenantScope()
	source := domain.SourceInstance{
		ID:                  store.NewID("src"),
		TenantID:            tenantID,
		ResourceScope:       scope,
		CreatedBy:           auth.User.ID,
		Name:                input.Name,
		Type:                input.Type,
		Protocol:            normalizeSourceProtocol(input.Type, input.Protocol),
		Host:                input.Host,
		Port:                input.Port,
		StreamLoadHTTPPort:  input.StreamLoadHTTPPort,
		DatabaseName:        input.DatabaseName,
		DiscoveredDatabases: normalizeDatabaseNameList(nil, input.DatabaseName),
		Username:            input.Username,
		Password:            input.Password,
		Brokers:             input.Brokers,
		Topic:               input.Topic,
		ConsumerGroup:       input.ConsumerGroup,
		SecurityProtocol:    input.SecurityProtocol,
		ConnectionOptions:   input.ConnectionOptions,
		Status:              "draft",
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	source.Databases = mergeDatabaseNames(source.DatabaseName, source.DiscoveredDatabases)
	return s.store.CreateSource(source)
}

func (s *SourceService) Update(auth AuthContext, id string, input UpdateSourceInput) (domain.SourceInstance, error) {
	if !canManageSources(auth) {
		return domain.SourceInstance{}, sourceManagePermissionError()
	}
	source, err := s.store.GetSource(auth.CurrentTenantID, id)
	if err != nil {
		return domain.SourceInstance{}, err
	}
	if source.Type == domain.SourceTypeExcel {
		return domain.SourceInstance{}, errors.New("Excel 数据源不支持编辑连接信息，请删除后重新上传")
	}
	if source.Type == domain.SourceTypePaimon || input.Type == domain.SourceTypePaimon {
		return domain.SourceInstance{}, errors.New("Paimon 数据源请按现有 Paimon 目录配置接入")
	}
	if input.Type == domain.SourceTypeExcel {
		return domain.SourceInstance{}, errors.New("Excel 数据源请使用上传入口创建")
	}
	input, err = normalizeUpdateSourceInput(source, input)
	if err != nil {
		return domain.SourceInstance{}, err
	}

	source.Name = input.Name
	source.Type = input.Type
	source.Protocol = normalizeSourceProtocol(input.Type, input.Protocol)
	source.Host = input.Host
	source.Port = input.Port
	source.StreamLoadHTTPPort = input.StreamLoadHTTPPort
	source.DatabaseName = input.DatabaseName
	source.DiscoveredDatabases = normalizeDatabaseNameList(nil, source.DatabaseName)
	source.Username = input.Username
	if input.Type == domain.SourceTypeMongoDB {
		source.Password = input.Password
	} else if input.Password != "" {
		source.Password = input.Password
	}
	source.Brokers = input.Brokers
	source.Topic = input.Topic
	source.ConsumerGroup = input.ConsumerGroup
	source.SecurityProtocol = input.SecurityProtocol
	source.ConnectionOptions = input.ConnectionOptions
	source.Status = "draft"
	source.LastTestedAt = nil
	source.UpdatedAt = time.Now()
	source.Databases = mergeDatabaseNames(source.DatabaseName, source.DiscoveredDatabases)

	return source, s.store.UpdateSource(source)
}

func (s *SourceService) Test(auth AuthContext, id string) (domain.SourceInstance, error) {
	if !canManageSources(auth) {
		return domain.SourceInstance{}, sourceManagePermissionError()
	}
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, id)
	if err != nil {
		return domain.SourceInstance{}, err
	}
	if source.Type == domain.SourceTypeExcel {
		now := time.Now()
		source.Status = "ready"
		source.LastTestedAt = &now
		source.UpdatedAt = now
		source.Databases = mergeDatabaseNames(source.DatabaseName, source.DiscoveredDatabases)
		return source, s.store.UpdateSource(source)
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
	if source.Type == domain.SourceTypeDoris {
		if err := probeDorisStreamLoad(ctx, source); err != nil {
			return domain.SourceInstance{}, err
		}
	}
	if databases, err := probe.DiscoverDatabases(ctx); err == nil {
		source.DiscoveredDatabases = mergeDatabaseNames(source.DatabaseName, source.DiscoveredDatabases, databases)
	} else {
		source.DiscoveredDatabases = mergeDatabaseNames(source.DatabaseName, source.DiscoveredDatabases)
	}

	now := time.Now()
	source.Status = "ready"
	source.LastTestedAt = &now
	source.UpdatedAt = now
	source.Databases = mergeDatabaseNames(source.DatabaseName, source.DiscoveredDatabases)
	return source, s.store.UpdateSource(source)
}

func (s *SourceService) Discover(auth AuthContext, id string, input DiscoverSourceInput) ([]domain.SourceTable, error) {
	if !canManageSources(auth) {
		return nil, sourceManagePermissionError()
	}
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, id)
	if err != nil {
		return nil, err
	}
	if source.Type == domain.SourceTypeExcel {
		return s.store.ListUsableTables(auth.CurrentTenantID, id)
	}

	databaseNames, err := s.discoverDatabaseNames(source, input.DatabaseNames)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tables := make([]domain.SourceTable, 0)
	for _, databaseName := range databaseNames {
		probeSource := source
		probeSource.DatabaseName = databaseName
		probe, err := newSourceProbeWithDefault(probeSource, source.DatabaseName)
		if err != nil {
			return nil, err
		}
		discoveredTables, err := probe.Discover(ctx)
		if err != nil {
			return nil, err
		}
		tables = append(tables, discoveredTables...)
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

	if err := s.store.ReplaceTablesForDatabases(id, databaseNames, tables); err != nil {
		return nil, err
	}
	return tables, nil
}

func (s *SourceService) ListTables(auth AuthContext, id string) ([]domain.SourceTable, error) {
	if !canManageSources(auth) {
		return nil, sourceManagePermissionError()
	}
	if _, err := s.store.GetSource(auth.CurrentTenantID, id); err != nil {
		return nil, err
	}
	return s.store.ListTables(auth.CurrentTenantID, id)
}

func (s *SourceService) ListTablesPage(
	auth AuthContext,
	id string,
	page int,
	pageSize int,
	filter SourceTablePageFilter,
) (SourceTablePage, error) {
	if !canManageSources(auth) {
		return SourceTablePage{}, sourceManagePermissionError()
	}
	if _, err := s.store.GetSource(auth.CurrentTenantID, id); err != nil {
		return SourceTablePage{}, err
	}

	page, pageSize = normalizeSourceTablePage(page, pageSize)
	items, total, databaseNames, err := s.store.ListTablesPage(
		auth.CurrentTenantID,
		id,
		page,
		pageSize,
		store.SourceTableListFilter{
			Query:    filter.Query,
			Database: filter.Database,
		},
	)
	if err != nil {
		return SourceTablePage{}, err
	}

	return SourceTablePage{
		Items:         items,
		Total:         total,
		Page:          page,
		PageSize:      pageSize,
		DatabaseNames: databaseNames,
	}, nil
}

func normalizeSourceTablePage(page int, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func (s *SourceService) ListUsableTables(auth AuthContext, sourceID string) ([]UsableSourceTable, error) {
	if _, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID); err != nil {
		return nil, err
	}

	tables, err := s.store.ListUsableTableSummaries(auth.CurrentTenantID, sourceID)
	if err != nil {
		return nil, err
	}

	result := make([]UsableSourceTable, 0, len(tables))
	for _, table := range tables {
		result = append(result, UsableSourceTable{
			ID:           table.ID,
			DatabaseName: table.DatabaseName,
			TableName:    table.TableName,
			PrimaryKey:   table.PrimaryKey,
			UpdateColumn: table.UpdateColumn,
		})
	}
	return result, nil
}

func (s *SourceService) GetUsableTable(auth AuthContext, sourceID, tableID string) (UsableSourceTableDetail, error) {
	if _, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID); err != nil {
		return UsableSourceTableDetail{}, err
	}

	table, err := s.store.GetUsableTable(auth.CurrentTenantID, sourceID, tableID)
	if err != nil {
		return UsableSourceTableDetail{}, err
	}

	scope := "当前租户"
	if table.ResourceScope == domain.ResourceScopePlatformInternal {
		scope = "平台托管"
	}

	return UsableSourceTableDetail{
		ID:           table.ID,
		SourceID:     table.SourceID,
		DatabaseName: table.DatabaseName,
		TableName:    table.TableName,
		PrimaryKey:   table.PrimaryKey,
		UpdateColumn: table.UpdateColumn,
		Columns:      table.Columns,
		Scope:        scope,
	}, nil
}

func (s *SourceService) Delete(auth AuthContext, id string) error {
	if !canManageSources(auth) {
		return sourceManagePermissionError()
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
	if sourceType == domain.SourceTypeMongoDB {
		return normalizeMongoDBProtocol(protocol)
	}
	if sourceType == domain.SourceTypeKafka {
		// Kafka broker traffic is always TCP. HTTP/HTTPS may be used by an
		// external listener or REST Proxy, but those are not broker protocols.
		return "tcp"
	}
	if sourceType != domain.SourceTypeClickHouse {
		return ""
	}

	switch domain.ClickHouseProtocol(strings.ToLower(strings.TrimSpace(protocol))) {
	case domain.ClickHouseProtocolHTTP:
		return string(domain.ClickHouseProtocolHTTP)
	case domain.ClickHouseProtocolHTTPS:
		return string(domain.ClickHouseProtocolHTTPS)
	case domain.ClickHouseProtocolNative:
		return string(domain.ClickHouseProtocolNative)
	default:
		// HTTP is the safe default for ClickHouse installations exposed by the
		// bundled/local Service (8123). Native TCP (9000/9440) must be selected
		// explicitly so an omitted protocol can never silently switch interfaces.
		return string(domain.ClickHouseProtocolHTTP)
	}
}

func (s *SourceService) attachSourceDatabases(auth AuthContext, sources []domain.SourceInstance) ([]domain.SourceInstance, error) {
	if len(sources) == 0 {
		return sources, nil
	}
	sourceIDs := make([]string, 0, len(sources))
	for _, source := range sources {
		sourceIDs = append(sourceIDs, source.ID)
	}
	discoveredDatabases, err := s.store.ListSourceDatabases(auth.CurrentTenantID, sourceIDs)
	if err != nil {
		return nil, err
	}
	for i := range sources {
		sources[i].Databases = mergeDatabaseNames(
			sources[i].DatabaseName,
			sources[i].DiscoveredDatabases,
			discoveredDatabases[sources[i].ID],
		)
	}
	return sources, nil
}

func sourceDatabaseMap(sources []domain.SourceInstance) map[string][]string {
	result := make(map[string][]string, len(sources))
	for _, source := range sources {
		result[source.ID] = mergeDatabaseNames(source.DatabaseName, source.Databases, source.DiscoveredDatabases)
	}
	return result
}

func (s *SourceService) discoverDatabaseNames(source domain.SourceInstance, requested []string) ([]string, error) {
	databases := normalizeDatabaseNameList(requested, "")
	if len(databases) > 0 {
		return databases, nil
	}
	return normalizeDatabaseNameList([]string{source.DatabaseName}, source.DatabaseName), nil
}

func normalizeDatabaseNameList(values []string, fallback string) []string {
	seen := make(map[string]bool, len(values)+1)
	result := make([]string, 0, len(values)+1)
	add := func(value string) {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || seen[trimmed] {
			return
		}
		seen[trimmed] = true
		result = append(result, trimmed)
	}
	add(fallback)
	for _, value := range values {
		add(value)
	}
	return result
}

func mergeDatabaseNames(fallback string, groups ...[]string) []string {
	values := make([]string, 0)
	for _, group := range groups {
		values = append(values, group...)
	}
	return normalizeDatabaseNameList(values, fallback)
}

func normalizeCreateSourceInput(input CreateSourceInput) (CreateSourceInput, error) {
	switch input.Type {
	case domain.SourceTypeKafka:
		return normalizeKafkaCreateInput(input)
	case domain.SourceTypeMySQL, domain.SourceTypePostgreSQL, domain.SourceTypeClickHouse, domain.SourceTypeDoris:
		input.Name = strings.TrimSpace(input.Name)
		input.Host = strings.TrimSpace(input.Host)
		input.DatabaseName = strings.TrimSpace(input.DatabaseName)
		input.Username = strings.TrimSpace(input.Username)
		input.Password = strings.TrimSpace(input.Password)
		input.Host = strings.TrimSuffix(strings.TrimPrefix(input.Host, "http://"), "/")
		input.Host = strings.TrimSuffix(strings.TrimPrefix(input.Host, "https://"), "/")
		input.Protocol = normalizeSourceProtocol(input.Type, input.Protocol)
		input.ConnectionOptions = strings.TrimSpace(input.ConnectionOptions)
		if input.Type != domain.SourceTypePaimon {
			port, err := normalizeSourceStreamLoadHTTPPort(input.Type, input.StreamLoadHTTPPort)
			if err != nil {
				return input, err
			}
			input.StreamLoadHTTPPort = port
		}
		if input.Type == domain.SourceTypeClickHouse {
			options, err := parseClickHouseConnectionOptions(input.ConnectionOptions)
			if err != nil {
				return input, err
			}
			input.ConnectionOptions = options.normalizedInput
		} else if input.Type == domain.SourceTypePostgreSQL {
			options, err := parsePostgreSQLConnectionOptions(input.ConnectionOptions)
			if err != nil {
				return input, err
			}
			input.ConnectionOptions = options.normalizedInput
		} else if input.Type != domain.SourceTypePaimon {
			options, err := parseMySQLConnectionOptions(input.ConnectionOptions)
			if err != nil {
				return input, err
			}
			input.ConnectionOptions = options.normalizedInput
		}
		return input, nil
	case domain.SourceTypeMongoDB:
		return normalizeMongoDBCreateInput(input)
	default:
		return input, fmt.Errorf("unsupported source type: %s", input.Type)
	}
}

func normalizeUpdateSourceInput(existing domain.SourceInstance, input UpdateSourceInput) (UpdateSourceInput, error) {
	switch input.Type {
	case domain.SourceTypeKafka:
		return normalizeKafkaUpdateInput(existing, input)
	case domain.SourceTypeMySQL, domain.SourceTypePostgreSQL, domain.SourceTypeClickHouse, domain.SourceTypeDoris:
		input.Name = strings.TrimSpace(input.Name)
		input.Host = strings.TrimSpace(input.Host)
		input.DatabaseName = strings.TrimSpace(input.DatabaseName)
		input.Username = strings.TrimSpace(input.Username)
		input.Password = strings.TrimSpace(input.Password)
		input.Host = strings.TrimSuffix(strings.TrimPrefix(input.Host, "http://"), "/")
		input.Host = strings.TrimSuffix(strings.TrimPrefix(input.Host, "https://"), "/")
		input.Protocol = normalizeSourceProtocol(input.Type, input.Protocol)
		input.ConnectionOptions = strings.TrimSpace(input.ConnectionOptions)
		if input.Type == domain.SourceTypeDoris && input.StreamLoadHTTPPort == 0 && existing.Type == domain.SourceTypeDoris {
			input.StreamLoadHTTPPort = existing.StreamLoadHTTPPort
		}
		port, err := normalizeSourceStreamLoadHTTPPort(input.Type, input.StreamLoadHTTPPort)
		if err != nil {
			return input, err
		}
		input.StreamLoadHTTPPort = port
		if input.Type == domain.SourceTypeClickHouse {
			options, err := parseClickHouseConnectionOptions(input.ConnectionOptions)
			if err != nil {
				return input, err
			}
			input.ConnectionOptions = options.normalizedInput
		} else if input.Type == domain.SourceTypePostgreSQL {
			options, err := parsePostgreSQLConnectionOptions(input.ConnectionOptions)
			if err != nil {
				return input, err
			}
			input.ConnectionOptions = options.normalizedInput
		} else {
			options, err := parseMySQLConnectionOptions(input.ConnectionOptions)
			if err != nil {
				return input, err
			}
			input.ConnectionOptions = options.normalizedInput
		}
		return input, nil
	case domain.SourceTypeMongoDB:
		return normalizeMongoDBUpdateInput(existing, input)
	default:
		return input, fmt.Errorf("unsupported source type: %s", input.Type)
	}
}
