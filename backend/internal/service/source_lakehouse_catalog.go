package service

import (
	"errors"
	"sort"
	"strings"
)

func (s *SourceService) ListLakehouseCatalogTables(auth AuthContext) ([]LakehouseCatalogTable, error) {
	client, err := newIcebergRESTCatalogClient(s.cfg)
	if err != nil {
		return nil, err
	}
	tables, err := client.ListTables()
	if err != nil {
		return nil, err
	}
	return normalizeLakehouseCatalogTables(tables), nil
}

func (s *SourceService) GetLakehouseTableStructure(auth AuthContext, catalog, database, table string) (LakehouseTableStructureDetail, error) {
	_ = auth
	catalog = strings.TrimSpace(catalog)
	database = strings.TrimSpace(database)
	table = strings.TrimSpace(table)
	if catalog == "" || database == "" || table == "" {
		return LakehouseTableStructureDetail{}, errors.New("湖仓 Catalog、库和表不能为空")
	}
	if !strings.EqualFold(catalog, lakehouseFlinkCatalogName) {
		return LakehouseTableStructureDetail{}, errors.New("湖仓 Catalog 不存在")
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
