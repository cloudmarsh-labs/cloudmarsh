package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const cdcYAMLSameNameReplaceSymbol = "<>"

func (s *JobService) loadCDCYAMLSourceTables(
	auth AuthContext,
	sourceID string,
	fallbackTableID string,
	selectedTableIDs []string,
) (domain.SourceInstance, []domain.SourceTable, error) {
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID)
	if err != nil {
		return domain.SourceInstance{}, nil, err
	}

	ids := normalizeCDCYAMLSourceTableIDs(selectedTableIDs, fallbackTableID)
	if len(ids) == 0 {
		return domain.SourceInstance{}, nil, errors.New("请选择源表")
	}

	tables := make([]domain.SourceTable, 0, len(ids))
	databaseName := ""
	for _, id := range ids {
		table, err := s.store.GetUsableTable(auth.CurrentTenantID, sourceID, id)
		if err != nil {
			return domain.SourceInstance{}, nil, err
		}
		if databaseName == "" {
			databaseName = table.DatabaseName
		} else if !strings.EqualFold(databaseName, table.DatabaseName) {
			return domain.SourceInstance{}, nil, fmt.Errorf("CDC YAML 正则匹配当前仅支持同一源库下的多张表")
		}
		tables = append(tables, table)
	}

	return source, tables, nil
}

func validateCDCYAMLSourceWithTransforms(
	source domain.SourceInstance,
	tables []domain.SourceTable,
	transforms []domain.CDCYAMLTableTransform,
) error {
	if source.Type != domain.SourceTypeMySQL {
		return errors.New("CDC YAML 入湖第一版仅支持 MySQL 数据源")
	}
	for _, table := range tables {
		if len(primaryKeyColumns(table)) == 0 && !cdcYAMLTableHasCustomPrimaryKeys(table.ID, transforms) {
			return fmt.Errorf("CDC YAML 入湖需要源表 %s 存在主键或配置自定义唯一键，用于 Iceberg upsert", table.TableName)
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
	return len(config.SourceTableIDs) > 1 && strings.TrimSpace(config.SourceTablePattern) != ""
}

func cdcYAMLSourceSelector(source domain.SourceInstance, table domain.SourceTable, config domain.CDCYAMLJobConfig) string {
	databaseName := effectiveSourceDatabase(source, table)
	if isCDCYAMLPatternMode(config) {
		return fmt.Sprintf("%s.(%s)", databaseName, strings.TrimSpace(config.SourceTablePattern))
	}
	return fmt.Sprintf("%s.%s", databaseName, table.TableName)
}

func cdcYAMLTargetSelector(job domain.SyncJob, table domain.SourceTable, config domain.CDCYAMLJobConfig) string {
	if isCDCYAMLPatternMode(config) {
		return fmt.Sprintf("%s.%s", job.TargetDatabase, cdcYAMLSameNameReplaceSymbol)
	}
	return fmt.Sprintf("%s.%s", job.TargetDatabase, targetTableNameForCDCYAML(job, table, config))
}
