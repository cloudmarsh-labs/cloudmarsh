package service

import (
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

type BackfillSensorTableSummary struct {
	ID       string `json:"id"`
	Catalog  string `json:"catalog"`
	Database string `json:"database"`
	Table    string `json:"table"`
}

type BackfillSensorTableFieldOption struct {
	Name                           string                             `json:"name"`
	DataType                       string                             `json:"dataType"`
	IsPartitionKey                 bool                               `json:"isPartitionKey"`
	PartitionTransform             string                             `json:"partitionTransform,omitempty"`
	SupportedGranularities         []domain.BackfillSensorGranularity `json:"supportedGranularities"`
	PartitionStrategyGranularities []domain.BackfillSensorGranularity `json:"partitionStrategyGranularities"`
	DataFileStrategyGranularities  []domain.BackfillSensorGranularity `json:"dataFileStrategyGranularities"`
}

type BackfillSensorTableDetail struct {
	ID                        string                           `json:"id"`
	Catalog                   string                           `json:"catalog"`
	Database                  string                           `json:"database"`
	Table                     string                           `json:"table"`
	PartitionFields           []string                         `json:"partitionFields"`
	TimeFields                []BackfillSensorTableFieldOption `json:"timeFields"`
	DefaultDataFileFormat     string                           `json:"defaultDataFileFormat"`
	DataFileStrategySupported bool                             `json:"dataFileStrategySupported"`
	DataFileStrategyReason    string                           `json:"dataFileStrategyReason,omitempty"`
}

func (s *BackfillSensorService) ListTables(
	auth AuthContext,
	page int,
	pageSize int,
	filter BackfillSensorTableFilter,
) (BackfillSensorTablePage, error) {
	page, pageSize = normalizeBackfillSensorOptionPage(page, pageSize)
	tables, err := s.listCachedBackfillSensorTables()
	if err != nil {
		return BackfillSensorTablePage{}, err
	}
	filtered := filterBackfillSensorTables(tables, filter)
	items, total := backfillSensorPageSlice(filtered, page, pageSize)
	return BackfillSensorTablePage{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *BackfillSensorService) listCachedBackfillSensorTables() ([]BackfillSensorTableSummary, error) {
	s.tableCacheMu.Lock()
	defer s.tableCacheMu.Unlock()
	if !s.tableListCache.LoadedAt.IsZero() && time.Since(s.tableListCache.LoadedAt) < backfillSensorTableCacheTTL {
		return slices.Clone(s.tableListCache.Items), nil
	}
	client, err := newIcebergRESTCatalogClient(s.cfg)
	if err != nil {
		return nil, err
	}
	tables, err := client.ListTables()
	if err != nil {
		return nil, err
	}
	tables = normalizeLakehouseCatalogTables(tables)

	result := make([]BackfillSensorTableSummary, 0, len(tables))
	for _, table := range tables {
		result = append(result, BackfillSensorTableSummary{
			ID:       encodeBackfillTableID(table.Catalog, table.Database, table.Table),
			Catalog:  table.Catalog,
			Database: table.Database,
			Table:    table.Table,
		})
	}
	s.tableListCache = backfillSensorTableCatalogCache{
		LoadedAt: time.Now(),
		Items:    slices.Clone(result),
	}
	return result, nil
}

func (s *BackfillSensorService) GetTableDetail(auth AuthContext, id string) (BackfillSensorTableDetail, error) {
	catalog, database, table, err := decodeBackfillTableID(id)
	if err != nil {
		return BackfillSensorTableDetail{}, err
	}
	if strings.TrimSpace(catalog) == "" {
		catalog = lakehouseFlinkCatalogName
	}
	if cached, ok := s.getCachedBackfillSensorTableDetail(id); ok {
		return cached, nil
	}
	client, err := newIcebergRESTCatalogClient(s.cfg)
	if err != nil {
		return BackfillSensorTableDetail{}, err
	}
	structure, err := client.LoadTableStructure(database, table)
	if err != nil {
		return BackfillSensorTableDetail{}, err
	}
	detail := BackfillSensorTableDetail{
		ID:                        id,
		Catalog:                   catalog,
		Database:                  database,
		Table:                     table,
		PartitionFields:           backfillPartitionLabels(structure.PartitionFields),
		TimeFields:                backfillTimeFieldOptions(structure),
		DefaultDataFileFormat:     backfillTableDataFileFormat(structure),
		DataFileStrategySupported: backfillTableDataFileStrategySupported(structure),
		DataFileStrategyReason:    backfillTableDataFileStrategyReason(structure),
	}
	s.storeCachedBackfillSensorTableDetail(id, detail)
	return cloneBackfillSensorTableDetail(detail), nil
}

func (s *BackfillSensorService) getCachedBackfillSensorTableDetail(id string) (BackfillSensorTableDetail, bool) {
	if s == nil {
		return BackfillSensorTableDetail{}, false
	}
	s.tableDetailMu.RLock()
	entry, ok := s.tableDetailCache[id]
	s.tableDetailMu.RUnlock()
	if !ok {
		return BackfillSensorTableDetail{}, false
	}
	if entry.LoadedAt.IsZero() || time.Since(entry.LoadedAt) >= backfillSensorTableCacheTTL {
		s.tableDetailMu.Lock()
		current, stillOK := s.tableDetailCache[id]
		if stillOK && current.LoadedAt.Equal(entry.LoadedAt) {
			delete(s.tableDetailCache, id)
		}
		s.tableDetailMu.Unlock()
		return BackfillSensorTableDetail{}, false
	}
	return cloneBackfillSensorTableDetail(entry.Detail), true
}

func (s *BackfillSensorService) storeCachedBackfillSensorTableDetail(id string, detail BackfillSensorTableDetail) {
	if s == nil || strings.TrimSpace(id) == "" {
		return
	}
	s.tableDetailMu.Lock()
	if s.tableDetailCache == nil {
		s.tableDetailCache = make(map[string]backfillSensorTableDetailCache)
	}
	s.tableDetailCache[id] = backfillSensorTableDetailCache{
		LoadedAt: time.Now(),
		Detail:   cloneBackfillSensorTableDetail(detail),
	}
	s.tableDetailMu.Unlock()
}

func encodeBackfillTableID(catalog string, database string, table string) string {
	raw := strings.TrimSpace(catalog) + "\x00" + strings.TrimSpace(database) + "\x00" + strings.TrimSpace(table)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeBackfillTableID(id string) (string, string, string, error) {
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(id))
	if err != nil {
		return "", "", "", errors.New("无效的湖仓表标识")
	}
	parts := strings.Split(string(payload), "\x00")
	if len(parts) != 3 {
		return "", "", "", errors.New("无效的湖仓表标识")
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]), nil
}

func backfillPartitionLabels(fields []lakehousePartitionField) []string {
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		if strings.TrimSpace(field.Name) == "" {
			continue
		}
		result = append(result, field.Name)
	}
	return result
}

func backfillTimeFieldOptions(structure LakehouseTableStructure) []BackfillSensorTableFieldOption {
	partitionByField := make(map[string]lakehousePartitionField, len(structure.PartitionFields))
	for _, field := range structure.PartitionFields {
		if strings.TrimSpace(field.Name) == "" {
			continue
		}
		partitionByField[field.Name] = field
	}

	result := make([]BackfillSensorTableFieldOption, 0)
	for _, column := range structure.Columns {
		supported := supportedBackfillGranularities(column.DataType)
		if len(supported) == 0 {
			continue
		}
		partitionField, isPartitionKey := partitionByField[column.Name]
		result = append(result, BackfillSensorTableFieldOption{
			Name:                           column.Name,
			DataType:                       column.DataType,
			IsPartitionKey:                 isPartitionKey,
			PartitionTransform:             partitionField.Transform,
			SupportedGranularities:         supported,
			PartitionStrategyGranularities: partitionStrategyGranularities(column.DataType, partitionField.Transform, isPartitionKey),
			DataFileStrategyGranularities:  dataFileStrategyGranularities(structure, column.DataType),
		})
	}
	slices.SortFunc(result, func(left, right BackfillSensorTableFieldOption) int {
		switch {
		case left.IsPartitionKey && !right.IsPartitionKey:
			return -1
		case !left.IsPartitionKey && right.IsPartitionKey:
			return 1
		default:
			return strings.Compare(left.Name, right.Name)
		}
	})
	return result
}

func supportedBackfillGranularities(dataType string) []domain.BackfillSensorGranularity {
	normalized := strings.ToUpper(strings.TrimSpace(dataType))
	switch {
	case strings.Contains(normalized, "TIMESTAMP"), strings.Contains(normalized, "DATETIME"):
		return []domain.BackfillSensorGranularity{
			domain.BackfillSensorGranularityMonth,
			domain.BackfillSensorGranularityDay,
			domain.BackfillSensorGranularityHour,
		}
	case normalized == "DATE" || strings.Contains(normalized, " DATE"):
		return []domain.BackfillSensorGranularity{
			domain.BackfillSensorGranularityMonth,
			domain.BackfillSensorGranularityDay,
		}
	default:
		return nil
	}
}

func partitionStrategyGranularities(dataType string, transform string, isPartitionKey bool) []domain.BackfillSensorGranularity {
	if !isPartitionKey {
		return nil
	}
	normalizedTransform := strings.ToLower(strings.TrimSpace(transform))
	switch normalizedTransform {
	case "month":
		return []domain.BackfillSensorGranularity{domain.BackfillSensorGranularityMonth}
	case "day", "date":
		return []domain.BackfillSensorGranularity{
			domain.BackfillSensorGranularityMonth,
			domain.BackfillSensorGranularityDay,
		}
	case "hour":
		return []domain.BackfillSensorGranularity{
			domain.BackfillSensorGranularityMonth,
			domain.BackfillSensorGranularityDay,
			domain.BackfillSensorGranularityHour,
		}
	case "", "identity":
		return supportedBackfillGranularities(dataType)
	default:
		return nil
	}
}

func dataFileStrategyGranularities(structure LakehouseTableStructure, dataType string) []domain.BackfillSensorGranularity {
	if !backfillTableDataFileStrategySupported(structure) {
		return nil
	}
	return supportedBackfillGranularities(dataType)
}

func backfillTableDataFileFormat(structure LakehouseTableStructure) string {
	format := strings.ToUpper(strings.TrimSpace(structure.DefaultDataFileFormat))
	if format == "" {
		return "PARQUET"
	}
	return format
}

func backfillTableDataFileStrategySupported(structure LakehouseTableStructure) bool {
	return backfillTableDataFileFormat(structure) == "PARQUET"
}

func backfillTableDataFileStrategyReason(structure LakehouseTableStructure) string {
	if backfillTableDataFileStrategySupported(structure) {
		return ""
	}
	return fmt.Sprintf("当前表默认数据文件格式为 %s，暂不支持按增量 data file 精确读取业务时间字段", backfillTableDataFileFormat(structure))
}
