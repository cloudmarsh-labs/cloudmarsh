package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

// LakehouseCatalog is the hierarchical view used by permission editors and
// other UI surfaces.  The REST catalog itself exposes namespaces and table
// identifiers; the platform keeps that transport detail behind this stable
// response shape.
type LakehouseCatalog struct {
	Catalog   string                     `json:"catalog"`
	Databases []LakehouseCatalogDatabase `json:"databases"`
}

type LakehouseCatalogDatabase struct {
	Name   string   `json:"name"`
	Tables []string `json:"tables"`
}

func (s *SourceService) GetLakehouseCatalog(auth AuthContext) (LakehouseCatalog, error) {
	tables, err := s.ListLakehouseCatalogTables(auth)
	if err != nil {
		return LakehouseCatalog{}, err
	}
	byDatabase := make(map[string][]string)
	for _, table := range tables {
		database := strings.TrimSpace(table.Database)
		name := strings.TrimSpace(table.Table)
		if database == "" || name == "" {
			continue
		}
		known := byDatabase[database]
		if !containsString(known, name) {
			byDatabase[database] = append(known, name)
		}
	}
	databases := make([]LakehouseCatalogDatabase, 0, len(byDatabase))
	for database, names := range byDatabase {
		sort.Strings(names)
		databases = append(databases, LakehouseCatalogDatabase{Name: database, Tables: names})
	}
	sort.Slice(databases, func(i, j int) bool {
		return strings.ToLower(databases[i].Name) < strings.ToLower(databases[j].Name)
	})
	return LakehouseCatalog{Catalog: lakehouseFlinkCatalogName, Databases: databases}, nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func (s *SourceService) ListLakehouseCatalogTables(auth AuthContext) ([]LakehouseCatalogTable, error) {
	client, err := newIcebergRESTCatalogClient(s.cfg)
	if err != nil {
		return nil, err
	}
	tables, err := client.ListTables()
	if err != nil {
		return nil, err
	}
	tables = normalizeLakehouseCatalogTables(tables)
	if auth.GlobalRole == domain.GlobalRoleSuperAdmin || s.store == nil {
		return tables, nil
	}
	if strings.TrimSpace(auth.User.ID) == "" {
		return nil, errors.New("当前账号无法校验 SQL 权限")
	}
	groups, err := s.store.ListPermissionGroupsForUserTenant(auth.User.ID, auth.CurrentTenantID)
	if err != nil {
		return nil, fmt.Errorf("读取 SQL 权限组: %w", err)
	}
	filtered := make([]LakehouseCatalogTable, 0, len(tables))
	for _, table := range tables {
		ref := trinoTableReference{Catalog: strings.ToLower(table.Catalog), Database: strings.ToLower(table.Database), Table: strings.ToLower(table.Table)}
		if hasTrinoPermission(groups, ref, domain.DataPermissionActionSelect) {
			filtered = append(filtered, table)
		}
	}
	return filtered, nil
}

func (s *SourceService) GetLakehouseTableStructure(auth AuthContext, catalog, database, table string) (LakehouseTableStructureDetail, error) {
	catalog = strings.TrimSpace(catalog)
	database = strings.TrimSpace(database)
	table = strings.TrimSpace(table)
	if catalog == "" || database == "" || table == "" {
		return LakehouseTableStructureDetail{}, errors.New("湖仓 Catalog、库和表不能为空")
	}
	if !strings.EqualFold(catalog, lakehouseFlinkCatalogName) {
		return LakehouseTableStructureDetail{}, errors.New("湖仓 Catalog 不存在")
	}
	if err := s.authorizeCatalogTable(auth, catalog, database, table); err != nil {
		return LakehouseTableStructureDetail{}, err
	}

	client, err := newIcebergRESTCatalogClient(s.cfg)
	if err != nil {
		return LakehouseTableStructureDetail{}, err
	}
	structure, err := client.LoadTableStructure(database, table)
	if err != nil {
		return LakehouseTableStructureDetail{}, err
	}

	partitionByField := make(map[string]lakehousePartitionField, len(structure.PartitionFields))
	partitionFields := make([]string, 0, len(structure.PartitionFields))
	for _, field := range structure.PartitionFields {
		key := normalizedColumnKey(field.Name)
		if _, exists := partitionByField[key]; !exists {
			partitionByField[key] = field
		}
		label := strings.TrimSpace(field.SpecName)
		if label == "" {
			label = field.Name
		}
		if transform := strings.TrimSpace(field.Transform); transform != "" && transform != "identity" {
			label += " (" + transform + ")"
		}
		partitionFields = append(partitionFields, label)
	}

	identifierKeys := make([]string, 0)
	fields := make([]LakehouseTableStructureField, 0, len(structure.Columns))
	for _, column := range structure.Columns {
		if column.IsPrimaryKey {
			identifierKeys = append(identifierKeys, column.Name)
		}
		partition, isPartition := partitionByField[normalizedColumnKey(column.Name)]
		partitionSpec := ""
		if isPartition {
			partitionSpec = strings.TrimSpace(partition.Transform)
		}
		fields = append(fields, LakehouseTableStructureField{
			Name:           column.Name,
			DataType:       column.DataType,
			Nullable:       column.Nullable,
			IsPrimaryKey:   column.IsPrimaryKey,
			IsPartitionKey: isPartition,
			PartitionSpec:  partitionSpec,
		})
	}

	return LakehouseTableStructureDetail{
		Catalog:         catalog,
		Database:        database,
		Table:           table,
		Fields:          fields,
		IdentifierKeys:  identifierKeys,
		PartitionFields: partitionFields,
	}, nil
}

func (s *SourceService) authorizeCatalogTable(auth AuthContext, catalog, database, table string) error {
	if auth.GlobalRole == domain.GlobalRoleSuperAdmin || s.store == nil {
		return nil
	}
	if strings.TrimSpace(auth.User.ID) == "" {
		return errors.New("当前账号无法校验 SQL 权限")
	}
	groups, err := s.store.ListPermissionGroupsForUserTenant(auth.User.ID, auth.CurrentTenantID)
	if err != nil {
		return fmt.Errorf("读取 SQL 权限组: %w", err)
	}
	ref := trinoTableReference{Catalog: strings.ToLower(catalog), Database: strings.ToLower(database), Table: strings.ToLower(table)}
	if !hasTrinoPermission(groups, ref, domain.DataPermissionActionSelect) {
		return fmt.Errorf("无权查看：%s.%s.%s", catalog, database, table)
	}
	return nil
}

func normalizeLakehouseCatalogTables(tables []LakehouseCatalogTable) []LakehouseCatalogTable {
	seen := make(map[string]struct{}, len(tables))
	result := make([]LakehouseCatalogTable, 0, len(tables))
	for _, entry := range tables {
		catalog := strings.TrimSpace(entry.Catalog)
		database := strings.TrimSpace(entry.Database)
		table := strings.TrimSpace(entry.Table)
		if catalog == "" || database == "" || table == "" {
			continue
		}
		key := strings.ToLower(catalog) + "\x00" + strings.ToLower(database) + "\x00" + strings.ToLower(table)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, LakehouseCatalogTable{
			Catalog:  catalog,
			Database: database,
			Table:    table,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		left := strings.ToLower(result[i].Catalog + "\x00" + result[i].Database + "\x00" + result[i].Table)
		right := strings.ToLower(result[j].Catalog + "\x00" + result[j].Database + "\x00" + result[j].Table)
		return left < right
	})
	return result
}
