package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const cdcYAMLSameNameReplaceSymbol = "<>"

type cdcYAMLSourceSelection struct {
	Source         domain.SourceInstance
	Tables         []domain.SourceTable
	DatabaseTables []domain.SourceTable
	Database       string
	Scope          domain.CDCYAMLCaptureScope
}

func (selection cdcYAMLSourceSelection) anchorTable() domain.SourceTable {
	if len(selection.Tables) == 0 {
		return domain.SourceTable{}
	}
	return selection.Tables[0]
}

func (s *JobService) loadCDCYAMLSourceSelection(
	auth AuthContext,
	sourceID string,
	fallbackTableID string,
	sourceDatabase string,
	config domain.CDCYAMLJobConfig,
) (cdcYAMLSourceSelection, error) {
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID)
	if err != nil {
		return cdcYAMLSourceSelection{}, err
	}
	if err := validateCDCYAMLSourceType(source); err != nil {
		return cdcYAMLSourceSelection{}, err
	}

	scope := normalizeCDCYAMLCaptureScope(config.CaptureScope)
	if scope == domain.CDCYAMLCaptureScopeDatabase {
		databaseName := valueOrDefault(strings.TrimSpace(sourceDatabase), strings.TrimSpace(source.DatabaseName))
		if databaseName == "" {
			return cdcYAMLSourceSelection{}, errors.New("请选择源库")
		}
		available, err := s.store.ListUsableTableSummaries(auth.CurrentTenantID, sourceID)
		if err != nil {
			return cdcYAMLSourceSelection{}, err
		}
		databaseTables := make([]domain.SourceTable, 0, len(available))
		for _, table := range available {
			if strings.EqualFold(strings.TrimSpace(table.DatabaseName), databaseName) {
				databaseTables = append(databaseTables, table)
			}
		}
		return cdcYAMLSourceSelection{
			Source:         source,
			DatabaseTables: databaseTables,
			Database:       databaseName,
			Scope:          scope,
		}, nil
	}

	ids := normalizeCDCYAMLSourceTableIDs(config.SourceTableIDs, fallbackTableID)
	if len(ids) == 0 {
		return cdcYAMLSourceSelection{}, errors.New("请选择源表或集合")
	}

	tables := make([]domain.SourceTable, 0, len(ids))
	databaseName := ""
	for _, id := range ids {
		table, err := s.store.GetUsableTable(auth.CurrentTenantID, sourceID, id)
		if err != nil {
			return cdcYAMLSourceSelection{}, err
		}
		if databaseName == "" {
			databaseName = table.DatabaseName
		} else if !strings.EqualFold(databaseName, table.DatabaseName) {
			return cdcYAMLSourceSelection{}, fmt.Errorf("CDC 任务当前仅支持同一源库下的多张表或集合")
		}
		tables = append(tables, table)
	}

	return cdcYAMLSourceSelection{
		Source:   source,
		Tables:   tables,
		Database: databaseName,
		Scope:    scope,
	}, nil
}

func validateCDCYAMLSourceType(source domain.SourceInstance) error {
	switch source.Type {
	case domain.SourceTypeMySQL, domain.SourceTypeMongoDB:
		return nil
	default:
		return errors.New("CDC 任务当前仅支持 MySQL 或 MongoDB 数据源")
	}
}

func validateCDCYAMLSourceWithTransforms(
	source domain.SourceInstance,
	tables []domain.SourceTable,
	transforms []domain.CDCYAMLTableTransform,
) error {
	if err := validateCDCYAMLSourceType(source); err != nil {
		return err
	}
	for _, table := range tables {
		if len(primaryKeyColumns(table)) == 0 && !cdcYAMLTableHasCustomPrimaryKeys(table.ID, transforms) {
			return fmt.Errorf("CDC 任务入湖需要源表或集合 %s 存在主键或配置自定义唯一键，用于 Iceberg upsert", table.TableName)
		}
	}
	return nil
}

func cdcYAMLTableHasCustomPrimaryKeys(tableID string, transforms []domain.CDCYAMLTableTransform) bool {
	for _, transform := range transforms {
		if transform.SourceTableID == tableID && len(transform.PrimaryKeys) > 0 {
			return true
		}
	}
	return false
}

func buildCDCYAMLSourceTablePattern(tables []domain.SourceTable) string {
	if len(tables) <= 1 {
		return ""
	}
	parts := make([]string, 0, len(tables))
	seen := make(map[string]bool, len(tables))
	for _, table := range tables {
		name := strings.TrimSpace(table.TableName)
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		parts = append(parts, regexp.QuoteMeta(name))
	}
	if len(parts) <= 1 {
		return ""
	}
	return strings.Join(parts, "|")
}

func isCDCYAMLPatternMode(config domain.CDCYAMLJobConfig) bool {
	return !isCDCYAMLDatabaseScope(config) && len(config.SourceTableIDs) > 1 && strings.TrimSpace(config.SourceTablePattern) != ""
}

func isCDCYAMLDatabaseScope(config domain.CDCYAMLJobConfig) bool {
	return normalizeCDCYAMLCaptureScope(config.CaptureScope) == domain.CDCYAMLCaptureScopeDatabase
}

func cdcYAMLUsesSameNameExpansion(config domain.CDCYAMLJobConfig) bool {
	return isCDCYAMLDatabaseScope(config) || isCDCYAMLPatternMode(config)
}

func cdcYAMLSourceSelector(source domain.SourceInstance, table domain.SourceTable, config domain.CDCYAMLJobConfig) string {
	databaseName := effectiveSourceDatabase(source, table)
	if isCDCYAMLDatabaseScope(config) {
		return fmt.Sprintf("%s.\\.*", databaseName)
	}
	if isCDCYAMLPatternMode(config) {
		return fmt.Sprintf("%s.(%s)", databaseName, strings.TrimSpace(config.SourceTablePattern))
	}
	return fmt.Sprintf("%s.%s", databaseName, table.TableName)
}

func cdcYAMLSourceSelectorForTables(job domain.SyncJob, source domain.SourceInstance, tables []domain.SourceTable, config domain.CDCYAMLJobConfig) string {
	if isCDCYAMLDatabaseScope(config) {
		databaseName := valueOrDefault(strings.TrimSpace(job.SourceDatabase), strings.TrimSpace(source.DatabaseName))
		return fmt.Sprintf("%s.\\.*", databaseName)
	}
	if len(tables) == 0 {
		return ""
	}
	return cdcYAMLSourceSelector(source, tables[0], config)
}

func cdcYAMLTargetSelector(job domain.SyncJob, table domain.SourceTable, config domain.CDCYAMLJobConfig) string {
	if cdcYAMLUsesSameNameExpansion(config) {
		return fmt.Sprintf("%s.%s", job.TargetDatabase, cdcYAMLSameNameReplaceSymbol)
	}
	return fmt.Sprintf("%s.%s", job.TargetDatabase, targetTableNameForCDCYAML(job, table, config))
}

func cdcYAMLTargetSelectorForTables(job domain.SyncJob, tables []domain.SourceTable, config domain.CDCYAMLJobConfig) string {
	if cdcYAMLUsesSameNameExpansion(config) {
		return fmt.Sprintf("%s.%s", job.TargetDatabase, cdcYAMLSameNameReplaceSymbol)
	}
	if len(tables) == 0 {
		return ""
	}
	return cdcYAMLTargetSelector(job, tables[0], config)
}

func normalizeCDCYAMLCaptureScope(value domain.CDCYAMLCaptureScope) domain.CDCYAMLCaptureScope {
	if value == domain.CDCYAMLCaptureScopeDatabase {
		return domain.CDCYAMLCaptureScopeDatabase
	}
	return domain.CDCYAMLCaptureScopeTable
}
