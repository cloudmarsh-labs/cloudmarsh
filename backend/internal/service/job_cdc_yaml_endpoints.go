package service

import (
	"errors"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) loadCDCYAMLTargetSource(auth AuthContext, targetSourceID string) (domain.SourceInstance, error) {
	if isLakehouseEndpoint(targetSourceID) {
		return domain.SourceInstance{}, nil
	}
	target, err := s.store.GetUsableSource(auth.CurrentTenantID, targetSourceID)
	if err != nil {
		return domain.SourceInstance{}, err
	}
	if target.Type != domain.SourceTypeMongoDB {
		return domain.SourceInstance{}, errors.New("CDC 任务外部目标当前仅支持 MongoDB")
	}
	return target, nil
}

func normalizeCDCYAMLTransformsForTarget(
	targetSourceID string,
	selection cdcYAMLSourceSelection,
	transforms []domain.CDCYAMLTableTransform,
) ([]domain.CDCYAMLTableTransform, error) {
	if !isLakehouseEndpoint(targetSourceID) || selection.Scope == domain.CDCYAMLCaptureScopeDatabase {
		return nil, validateCDCYAMLSourceType(selection.Source)
	}
	normalized, err := normalizeCDCYAMLTableTransforms(transforms, selection.Tables)
	if err != nil {
		return nil, err
	}
	if err := validateCDCYAMLSourceWithTransforms(selection.Source, selection.Tables, normalized); err != nil {
		return nil, err
	}
	return normalized, nil
}

func cdcYAMLSourceJobFields(selection cdcYAMLSourceSelection) (string, string, string) {
	if selection.Scope == domain.CDCYAMLCaptureScopeDatabase {
		return "", selection.Database, "*"
	}
	table := selection.anchorTable()
	return table.ID, table.DatabaseName, table.TableName
}

func cdcYAMLSelectionTableIDs(selection cdcYAMLSourceSelection) []string {
	if selection.Scope == domain.CDCYAMLCaptureScopeDatabase {
		return nil
	}
	ids := make([]string, 0, len(selection.Tables))
	for _, table := range selection.Tables {
		ids = append(ids, table.ID)
	}
	return ids
}

func cdcYAMLDefaultLakehouseDatabase(sourceType domain.SourceType, sourceDatabase string) string {
	prefix := "mysql_sync"
	if sourceType == domain.SourceTypeMongoDB {
		prefix = "mongodb_sync"
	}
	if strings.TrimSpace(sourceDatabase) == "" {
		// Never persist the old "default_database" placeholder as a real
		// target; required-field validation reports it instead.
		return ""
	}
	return prefix + "_" + strings.TrimSpace(sourceDatabase)
}
