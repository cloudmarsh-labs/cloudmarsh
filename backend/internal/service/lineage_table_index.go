package service

import (
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

type lineageTableIndex struct {
	byID             map[string]domain.SourceTable
	byName           map[string]domain.SourceTable
	lakehouseByPath  map[string]struct{}
	lakehouseByTable map[string]lineageKnownLakehouseTable
}

type lineageKnownLakehouseTable struct {
	Catalog  string
	Database string
	Table    string
	Count    int
}

func (index lineageTableIndex) addLakehouseTable(sourceID string, catalog string, database string, table string) {
	if !isLakehouseEndpoint(sourceID) {
		return
	}
	catalog = strings.TrimSpace(catalog)
	database = strings.TrimSpace(database)
	table = strings.TrimSpace(table)
	if table == "" || database == "" {
		return
	}

	pathKey := lineageKnownLakehouseTableKey(catalog, database, table)
	if _, exists := index.lakehouseByPath[pathKey]; !exists {
		tableKey := strings.ToLower(table)
		known := index.lakehouseByTable[tableKey]
		if known.Count == 0 {
			known.Catalog = catalog
			known.Database = database
			known.Table = table
		}
		known.Count++
		index.lakehouseByTable[tableKey] = known
	}
	index.lakehouseByPath[pathKey] = struct{}{}
	index.lakehouseByPath[lineageKnownLakehouseTableKey("", database, table)] = struct{}{}
}

func (index lineageTableIndex) hasLakehouseTable(parts []string) bool {
	parts = cleanLineageSQLTableParts(parts)
	switch len(parts) {
	case 1:
		known := index.lakehouseByTable[strings.ToLower(parts[0])]
		return known.Count == 1
	case 2:
		_, ok := index.lakehouseByPath[lineageKnownLakehouseTableKey("", parts[0], parts[1])]
		return ok
	default:
		_, ok := index.lakehouseByPath[lineageKnownLakehouseTableKey(parts[len(parts)-3], parts[len(parts)-2], parts[len(parts)-1])]
		return ok
	}
}

func (index lineageTableIndex) resolveLakehouseTable(parts []string) (string, string, string, bool) {
	parts = cleanLineageSQLTableParts(parts)
	switch len(parts) {
	case 1:
		known := index.lakehouseByTable[strings.ToLower(parts[0])]
		if known.Count != 1 {
			return "", "", "", false
		}
		return known.Catalog, known.Database, known.Table, true
	case 2:
		if !index.hasLakehouseTable(parts) {
			return "", "", "", false
		}
		return "", parts[0], parts[1], true
	default:
		if !index.hasLakehouseTable(parts) {
			return "", "", "", false
		}
		return parts[len(parts)-3], parts[len(parts)-2], parts[len(parts)-1], true
	}
}

func lineageKnownLakehouseTableKey(catalog string, database string, table string) string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(catalog)),
		strings.ToLower(strings.TrimSpace(database)),
		strings.ToLower(strings.TrimSpace(table)),
	}, "\x00")
}

func hydrateLineageJobTables(job domain.SyncJob, index lineageTableIndex) domain.SyncJob {
	if !isLakehouseEndpoint(job.SourceID) {
		sourceDatabase := strings.TrimSpace(job.SourceDatabase)
		sourceTable := strings.TrimSpace(job.SourceTable)
		if sourceDatabase == "" || sourceTable == "" {
			if table, ok := index.byID[lineageTableIDKey(job.SourceID, job.SourceTableID)]; ok {
				if sourceDatabase == "" {
					job.SourceDatabase = table.DatabaseName
				}
				if sourceTable == "" {
					job.SourceTable = table.TableName
				}
			}
		}
	}

	if !isLakehouseEndpoint(job.TargetSourceID) {
		targetDatabase := strings.TrimSpace(job.TargetDatabase)
		targetTable := strings.TrimSpace(job.TargetTable)
		if targetDatabase != "" && targetTable != "" {
			if table, ok := index.byName[lineageTableNameKey(job.TargetSourceID, targetDatabase, targetTable)]; ok {
				job.TargetDatabase = table.DatabaseName
				job.TargetTable = table.TableName
			}
		}
	}
	return job
}

func lineageTableIDKey(sourceID string, tableID string) string {
	return strings.TrimSpace(sourceID) + "\x00" + strings.TrimSpace(tableID)
}

func lineageTableNameKey(sourceID string, databaseName string, tableName string) string {
	return strings.Join([]string{
		strings.TrimSpace(sourceID),
		strings.TrimSpace(databaseName),
		strings.TrimSpace(tableName),
	}, "\x00")
}
