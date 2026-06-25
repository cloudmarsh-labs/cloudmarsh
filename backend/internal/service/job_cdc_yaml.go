package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func (s *JobService) normalizeCDCYAMLCreateInput(auth AuthContext, input CreateJobInput) (CreateJobInput, error) {
	input.JobType = domain.JobTypeCDCYAML
	input.TargetSourceID = domain.LakehouseSourceID
	input.SyncMode = domain.SyncModeCDC
	input.SQLMode = domain.SQLModeTemplate
	input.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}

	source, table, err := s.loadUsableSourceTableForTemplate(auth, input.SourceID, input.SourceTableID)
	if err != nil {
		return input, err
	}
	if err := validateCDCYAMLSource(source, table); err != nil {
		return input, err
	}

	input.SourceCatalog = ""
	input.SourceDatabase = table.DatabaseName
	input.SourceTable = table.TableName
	input.TargetCatalog = valueOrDefault(input.TargetCatalog, "lakehouse")
	input.TargetDatabase = valueOrDefault(input.TargetDatabase, "mysql_sync_"+table.DatabaseName)
	input.TargetTable = valueOrDefault(input.TargetTable, table.TableName)
	input.CDC = normalizeCDCYAMLCDCConfig(input.CDC)
	if err := validateCDCStartupConfig(domain.SourceTypeMySQL, input.CDC); err != nil {
		return input, err
	}
	return input, nil
}

func (s *JobService) updateCDCYAMLJob(auth AuthContext, job domain.SyncJob, input UpdateJobInput) (domain.SyncJob, error) {
	sourceID := job.SourceID
	sourceTableID := job.SourceTableID
	if job.Status == domain.JobStatusDraft {
		if strings.TrimSpace(input.SourceID) != "" {
			sourceID = normalizeEndpointID(input.SourceID)
		}
		if strings.TrimSpace(input.SourceTableID) != "" {
			sourceTableID = strings.TrimSpace(input.SourceTableID)
		}
	}

	source, table, err := s.loadUsableSourceTableForTemplate(auth, sourceID, sourceTableID)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if err := validateCDCYAMLSource(source, table); err != nil {
		return domain.SyncJob{}, err
	}

	cdc := normalizeCDCYAMLCDCConfig(input.CDC)
	cdc.ServerID = job.CDC.ServerID
	if cdc.ServerID == "" && job.CDCYAMLConfig != nil {
		cdc.ServerID = job.CDCYAMLConfig.ServerID
	}
	if err := validateCDCStartupConfig(domain.SourceTypeMySQL, cdc); err != nil {
		return domain.SyncJob{}, err
	}

	now := time.Now()
	job.JobType = domain.JobTypeCDCYAML
	job.Name = strings.TrimSpace(input.Name)
	job.SourceID = sourceID
	job.SourceTableID = sourceTableID
	job.SourceCatalog = ""
	job.SourceDatabase = table.DatabaseName
	job.SourceTable = table.TableName
	job.TargetSourceID = domain.LakehouseSourceID
	job.TargetCatalog = valueOrDefault(strings.TrimSpace(input.TargetCatalog), "lakehouse")
	job.TargetDatabase = valueOrDefault(strings.TrimSpace(input.TargetDatabase), "mysql_sync_"+table.DatabaseName)
	job.TargetTable = valueOrDefault(strings.TrimSpace(input.TargetTable), table.TableName)
	job.SyncMode = domain.SyncModeCDC
	job.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	job.Resources = normalizeResourceSpec(input.Resources)
	job.Incremental = domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}
	job.CDC = cdc
	job.CDCYAMLConfig = normalizeCDCYAMLConfigInput(input.CDCYAML, job, table, now)
	job.CDCYAMLConfig.ServerID = cdc.ServerID
	job.UpdatedAt = now

	if job.Name == "" {
		return domain.SyncJob{}, errors.New("任务名不能为空")
	}
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.SyncJob{}, err
	}
	if err := s.store.UpdateJob(job); err != nil {
		return domain.SyncJob{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, "")
	return job, nil
}

func validateCDCYAMLSource(source domain.SourceInstance, table domain.SourceTable) error {
	if source.Type != domain.SourceTypeMySQL {
		return errors.New("CDC YAML 入湖第一版仅支持 MySQL 数据源")
	}
	if len(primaryKeyColumns(table)) == 0 {
		return fmt.Errorf("CDC YAML 入湖需要源表 %s 存在主键，用于 Iceberg upsert", table.TableName)
	}
	return nil
}

func normalizeCDCYAMLCDCConfig(input domain.CDCConfig) domain.CDCConfig {
	if input.StartupMode == "" {
		input.StartupMode = domain.CDCStartupModeInitial
	}
	input = normalizeCDCConfig(input)
	input.ServerID = ""
	if input.StartupMode != domain.CDCStartupModeTimestamp {
		input.StartupTimestampMillis = ""
	}
	if input.StartupMode != domain.CDCStartupModeSpecificOffset {
		input.StartupOffsetFile = ""
		input.StartupOffsetPos = ""
	}
	return input
}

func normalizeCDCYAMLConfigInput(input domain.CDCYAMLJobConfig, job domain.SyncJob, table domain.SourceTable, now time.Time) *domain.CDCYAMLJobConfig {
	config := input
	if job.CDCYAMLConfig != nil {
		config.ID = valueOrDefault(config.ID, job.CDCYAMLConfig.ID)
		config.CreatedAt = job.CDCYAMLConfig.CreatedAt
	}
	if config.ID == "" {
		config.ID = store.NewID("cdcyaml")
	}
	if config.CreatedAt.IsZero() {
		config.CreatedAt = now
	}
	config.JobID = job.ID
	config.TenantID = job.TenantID
	config.ResourceScope = job.ResourceScope
	config.SourceTableIDs = normalizeCDCYAMLSourceTableIDs(config.SourceTableIDs, job.SourceTableID)
	config.RouteMode = normalizeCDCYAMLRouteMode(config.RouteMode)
	config.SchemaEvolution = normalizeCDCYAMLSchemaEvolution(config.SchemaEvolution)
	config.IcebergFormatVersion = "2"
	config.CheckpointInterval = normalizeCDCYAMLCheckpointInterval(config.CheckpointInterval)
	normalizeCDCYAMLTransformConfig(&config, table)
	config.UpdatedAt = now
	return &config
}

func normalizeCDCYAMLSourceTableIDs(values []string, primary string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values)+1)
	for _, value := range append([]string{primary}, values...) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func normalizeCDCYAMLRouteMode(value domain.CDCYAMLRouteMode) domain.CDCYAMLRouteMode {
	switch value {
	case domain.CDCYAMLRouteDatabasePrefix, domain.CDCYAMLRouteCustom:
		return value
	default:
		return domain.CDCYAMLRouteSameName
	}
}

func normalizeCDCYAMLSchemaEvolution(value domain.CDCYAMLSchemaEvolution) domain.CDCYAMLSchemaEvolution {
	switch value {
	case domain.CDCYAMLSchemaEvolutionEvolve,
		domain.CDCYAMLSchemaEvolutionTryEvolve,
		domain.CDCYAMLSchemaEvolutionException,
		domain.CDCYAMLSchemaEvolutionIgnore:
		return value
	default:
		return domain.CDCYAMLSchemaEvolutionLenient
	}
}

func normalizeCDCYAMLCheckpointInterval(value string) string {
	switch strings.TrimSpace(value) {
	case "30s", "60s", "5min":
		return strings.TrimSpace(value)
	default:
		return "60s"
	}
}

func normalizeResourceSpec(resources domain.ResourceSpec) domain.ResourceSpec {
	if resources.JobManagerMemory == "" {
		resources.JobManagerMemory = "1024m"
	}
	if resources.TaskManagerMemory == "" {
		resources.TaskManagerMemory = "1024m"
	}
	if resources.TaskManagerReplicas < 1 {
		resources.TaskManagerReplicas = 1
	}
	if resources.Parallelism < 1 {
		resources.Parallelism = 1
	}
	return resources
}
