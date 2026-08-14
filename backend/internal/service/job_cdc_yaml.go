package service

import (
	"errors"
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

	source, tables, err := s.loadCDCYAMLSourceTables(auth, input.SourceID, input.SourceTableID, input.CDCYAML.SourceTableIDs)
	if err != nil {
		return input, err
	}
	table := tables[0]

	input.SourceTableID = table.ID
	input.SourceCatalog = ""
	input.SourceDatabase = table.DatabaseName
	input.SourceTable = table.TableName
	input.TargetCatalog = valueOrDefault(input.TargetCatalog, "lakehouse")
	input.TargetDatabase = valueOrDefault(input.TargetDatabase, "mysql_sync_"+table.DatabaseName)
	input.TargetTable = valueOrDefault(input.TargetTable, table.TableName)
	input.CDC = normalizeCDCYAMLCDCConfig(input.CDC)
	tableTransforms, err := normalizeCDCYAMLTableTransforms(input.CDCYAML.TableTransforms, tables)
	if err != nil {
		return input, err
	}
	if err := validateCDCYAMLSourceWithTransforms(source, tables, tableTransforms); err != nil {
		return input, err
	}
	input.CDC.TableTransforms = tableTransforms
	if err := validateCDCStartupConfig(domain.SourceTypeMySQL, input.CDC); err != nil {
		return input, err
	}
	return input, nil
}

func (s *JobService) updateCDCYAMLJob(auth AuthContext, job domain.SyncJob, input UpdateJobInput) (domain.SyncJob, error) {
	sourceID := job.SourceID
	sourceTableID := job.SourceTableID
	sourceTableIDs := make([]string, 0)
	if job.CDCYAMLConfig != nil {
		sourceTableIDs = append(sourceTableIDs, job.CDCYAMLConfig.SourceTableIDs...)
	}
	if job.Status == domain.JobStatusDraft {
		if strings.TrimSpace(input.SourceID) != "" {
			sourceID = normalizeEndpointID(input.SourceID)
		}
		if strings.TrimSpace(input.SourceTableID) != "" {
			sourceTableID = strings.TrimSpace(input.SourceTableID)
		}
		sourceTableIDs = resolveCDCYAMLSelectedTableIDs(sourceTableIDs, input.SourceTableID, input.CDCYAML.SourceTableIDs)
	}

	source, tables, err := s.loadCDCYAMLSourceTables(auth, sourceID, sourceTableID, sourceTableIDs)
	if err != nil {
		return domain.SyncJob{}, err
	}
	table := tables[0]

	cdc := normalizeCDCYAMLCDCConfig(input.CDC)
	requestedTransforms := input.CDCYAML.TableTransforms
	if requestedTransforms == nil {
		requestedTransforms = job.CDC.TableTransforms
		if requestedTransforms == nil && job.CDCYAMLConfig != nil {
			requestedTransforms = legacyCDCYAMLTableTransforms(*job.CDCYAMLConfig)
		}
	}
	tableTransforms, err := normalizeCDCYAMLTableTransforms(requestedTransforms, tables)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if err := validateCDCYAMLSourceWithTransforms(source, tables, tableTransforms); err != nil {
		return domain.SyncJob{}, err
	}
	cdc.TableTransforms = tableTransforms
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
	job.SourceTableID = table.ID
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
	job.CDCYAMLConfig = normalizeCDCYAMLConfigInput(input.CDCYAML, job, table, tables, now)
	job.CDCYAMLConfig.TableTransforms = cloneCDCYAMLTableTransforms(tableTransforms)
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
	attachCDCYAMLTableTransforms(&job)
	return job, nil
}

func normalizeCDCYAMLCDCConfig(input domain.CDCConfig) domain.CDCConfig {
	tableTransforms := cloneCDCYAMLTableTransforms(input.TableTransforms)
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
	input.TableTransforms = tableTransforms
	return input
}

func normalizeCDCYAMLConfigInput(input domain.CDCYAMLJobConfig, job domain.SyncJob, table domain.SourceTable, selectedTables []domain.SourceTable, now time.Time) *domain.CDCYAMLJobConfig {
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
	config.SourceTableIDs = normalizeCDCYAMLSourceTableIDs(config.SourceTableIDs, table.ID)
	config.SourceTablePattern = buildCDCYAMLSourceTablePattern(selectedTables)
	if len(config.SourceTableIDs) > 1 {
		config.RouteMode = domain.CDCYAMLRouteSameName
	}
	config.RouteMode = normalizeCDCYAMLRouteMode(config.RouteMode)
	config.SchemaEvolution = normalizeCDCYAMLSchemaEvolution(config.SchemaEvolution)
	config.IcebergFormatVersion = "2"
	config.CheckpointInterval = normalizeCDCYAMLCheckpointInterval(config.CheckpointInterval)
	normalizeCDCYAMLTransformConfig(&config, table)
	config.TableTransforms = cloneCDCYAMLTableTransforms(job.CDC.TableTransforms)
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

func resolveCDCYAMLSelectedTableIDs(existing []string, primary string, values []string) []string {
	if len(values) > 0 {
		return append([]string(nil), values...)
	}

	primary = strings.TrimSpace(primary)
	if primary == "" {
		return append([]string(nil), existing...)
	}

	if len(existing) == 0 {
		return []string{primary}
	}

	if strings.EqualFold(strings.TrimSpace(existing[0]), primary) {
		return append([]string(nil), existing...)
	}

	for _, value := range existing {
		if strings.EqualFold(strings.TrimSpace(value), primary) {
			return []string{primary}
		}
	}

	return []string{primary}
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

func (s *JobService) buildCDCYAMLPreview(auth AuthContext, job domain.SyncJob) (domain.ArtifactPreview, error) {
	selectedTableIDs := []string(nil)
	if job.CDCYAMLConfig != nil {
		selectedTableIDs = job.CDCYAMLConfig.SourceTableIDs
	}
	source, tables, err := s.loadCDCYAMLSourceTables(auth, job.SourceID, job.SourceTableID, selectedTableIDs)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return s.templates.BuildCDCYAML(job, source, tables)
	}
	tableTransforms, err := normalizeCDCYAMLTableTransforms(job.CDC.TableTransforms, tables)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if err := validateCDCYAMLSourceWithTransforms(source, tables, tableTransforms); err != nil {
		return domain.ArtifactPreview{}, err
	}
	job.CDC.TableTransforms = tableTransforms
	if job.CDCYAMLConfig != nil {
		job.CDCYAMLConfig.TableTransforms = cloneCDCYAMLTableTransforms(tableTransforms)
	}
	return s.templates.BuildCDCYAML(job, source, tables)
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
