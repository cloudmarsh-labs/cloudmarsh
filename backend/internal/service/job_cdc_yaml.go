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
	input.TargetSourceID = normalizeEndpointID(input.TargetSourceID)
	input.SyncMode = domain.SyncModeCDC
	input.SQLMode = domain.SQLModeTemplate
	input.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	input.CDCYAML.CaptureScope = normalizeCDCYAMLCaptureScope(input.CDCYAML.CaptureScope)

	selection, err := s.loadCDCYAMLSourceSelection(
		auth,
		input.SourceID,
		input.SourceTableID,
		input.SourceDatabase,
		input.CDCYAML,
	)
	if err != nil {
		return input, err
	}
	target, err := s.loadCDCYAMLTargetSource(auth, input.TargetSourceID)
	if err != nil {
		return input, err
	}

	input.SourceTableID, input.SourceDatabase, input.SourceTable = cdcYAMLSourceJobFields(selection)
	input.SourceCatalog = ""
	input.TargetCatalog, input.TargetDatabase, input.TargetTable = normalizeCDCYAMLTargetFields(
		input.TargetSourceID,
		target,
		selection,
		input.TargetCatalog,
		input.TargetDatabase,
		input.TargetTable,
	)
	input.CDCYAML.SourceTableIDs = cdcYAMLSelectionTableIDs(selection)
	input.CDC = normalizeCDCYAMLCDCConfig(input.CDC)
	input.allocateCDCServerID = selection.Source.Type == domain.SourceTypeMySQL
	if selection.Source.Type == domain.SourceTypeMongoDB {
		input.CDC.ServerID = ""
		input.CDC.ServerTimeZone = ""
	}
	tableTransforms, err := normalizeCDCYAMLTransformsForTarget(
		input.TargetSourceID,
		selection,
		input.CDCYAML.TableTransforms,
	)
	if err != nil {
		return input, err
	}
	input.CDC.TableTransforms = tableTransforms
	input.CDCYAML.TableTransforms = cloneCDCYAMLTableTransforms(tableTransforms)
	if err := validateCDCStartupConfig(selection.Source.Type, input.CDC); err != nil {
		return input, err
	}
	return input, nil
}

func (s *JobService) updateCDCYAMLJob(auth AuthContext, job domain.SyncJob, input UpdateJobInput) (domain.SyncJob, error) {
	sourceID := job.SourceID
	sourceTableID := job.SourceTableID
	sourceDatabase := job.SourceDatabase
	targetSourceID := job.TargetSourceID
	configInput := input.CDCYAML
	sourceTableIDs := []string(nil)
	captureScope := domain.CDCYAMLCaptureScopeTable
	if job.CDCYAMLConfig != nil {
		sourceTableIDs = append(sourceTableIDs, job.CDCYAMLConfig.SourceTableIDs...)
		captureScope = normalizeCDCYAMLCaptureScope(job.CDCYAMLConfig.CaptureScope)
	}
	if configInput.CaptureScope == "" {
		configInput.CaptureScope = captureScope
	}
	captureScope = normalizeCDCYAMLCaptureScope(configInput.CaptureScope)
	if job.Status == domain.JobStatusDraft {
		if strings.TrimSpace(input.SourceID) != "" {
			sourceID = normalizeEndpointID(input.SourceID)
		}
		if strings.TrimSpace(input.TargetSourceID) != "" {
			targetSourceID = normalizeEndpointID(input.TargetSourceID)
		}
		if strings.TrimSpace(input.SourceDatabase) != "" {
			sourceDatabase = strings.TrimSpace(input.SourceDatabase)
		}
		if captureScope == domain.CDCYAMLCaptureScopeDatabase {
			sourceTableID = ""
			sourceTableIDs = nil
		} else {
			if strings.TrimSpace(input.SourceTableID) != "" {
				sourceTableID = strings.TrimSpace(input.SourceTableID)
			}
			sourceTableIDs = resolveCDCYAMLSelectedTableIDs(sourceTableIDs, input.SourceTableID, configInput.SourceTableIDs)
		}
	} else if captureScope == domain.CDCYAMLCaptureScopeDatabase {
		sourceTableID = ""
		sourceTableIDs = nil
	} else if submittedTableIDs := normalizeCDCYAMLSourceTableIDs(configInput.SourceTableIDs, ""); len(submittedTableIDs) > 0 {
		sourceTableIDs = submittedTableIDs
		sourceTableID = submittedTableIDs[0]
	}
	configInput.CaptureScope = captureScope
	configInput.SourceTableIDs = sourceTableIDs

	selection, err := s.loadCDCYAMLSourceSelection(
		auth,
		sourceID,
		sourceTableID,
		sourceDatabase,
		configInput,
	)
	if err != nil {
		return domain.SyncJob{}, err
	}
	target, err := s.loadCDCYAMLTargetSource(auth, targetSourceID)
	if err != nil {
		return domain.SyncJob{}, err
	}

	cdcInput := input.CDC
	if cdcInput.UpgradeMode == "" {
		cdcInput.UpgradeMode = job.CDC.UpgradeMode
	}
	cdc := normalizeCDCYAMLCDCConfig(cdcInput)
	requestedTransforms := configInput.TableTransforms
	if requestedTransforms == nil {
		requestedTransforms = job.CDC.TableTransforms
		if requestedTransforms == nil && job.CDCYAMLConfig != nil {
			requestedTransforms = legacyCDCYAMLTableTransforms(*job.CDCYAMLConfig)
		}
	}
	tableTransforms, err := normalizeCDCYAMLTransformsForTarget(targetSourceID, selection, requestedTransforms)
	if err != nil {
		return domain.SyncJob{}, err
	}
	cdc.TableTransforms = tableTransforms
	if selection.Source.Type == domain.SourceTypeMySQL {
		if cdc.ServerID == "" {
			cdc.ServerID = job.CDC.ServerID
			if cdc.ServerID == "" && job.CDCYAMLConfig != nil {
				cdc.ServerID = job.CDCYAMLConfig.ServerID
			}
		}
	} else {
		cdc.ServerID = ""
		cdc.ServerTimeZone = ""
	}
	if err := validateCDCStartupConfig(selection.Source.Type, cdc); err != nil {
		return domain.SyncJob{}, err
	}
	now := time.Now()
	sourceTableID, normalizedSourceDatabase, sourceTable := cdcYAMLSourceJobFields(selection)
	targetCatalog, targetDatabase, targetTable := normalizeCDCYAMLTargetFields(
		targetSourceID,
		target,
		selection,
		input.TargetCatalog,
		input.TargetDatabase,
		input.TargetTable,
	)
	job.JobType = domain.JobTypeCDCYAML
	job.Name = strings.TrimSpace(input.Name)
	job.SourceID = sourceID
	job.SourceTableID = sourceTableID
	job.SourceCatalog = ""
	job.SourceDatabase = normalizedSourceDatabase
	job.SourceTable = sourceTable
	job.TargetSourceID = targetSourceID
	job.TargetCatalog = targetCatalog
	job.TargetDatabase = targetDatabase
	job.TargetTable = targetTable
	job.SyncMode = domain.SyncModeCDC
	job.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	job.Resources = normalizeResourceSpec(input.Resources)
	job.Incremental = domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}
	job.CDC = cdc
	configInput.SourceTableIDs = cdcYAMLSelectionTableIDs(selection)
	configInput.TableTransforms = cloneCDCYAMLTableTransforms(tableTransforms)
	job.CDCYAMLConfig = normalizeCDCYAMLConfigInput(configInput, job, selection.anchorTable(), selection.Tables, now)
	job.CDCYAMLConfig.TableTransforms = cloneCDCYAMLTableTransforms(tableTransforms)
	job.CDCYAMLConfig.ServerID = cdc.ServerID
	job.UpdatedAt = now

	if job.Name == "" {
		return domain.SyncJob{}, errors.New("任务名不能为空")
	}
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.SyncJob{}, err
	}
	if err := s.store.UpdateCDCYAMLJob(job, selection.Source.Type == domain.SourceTypeMySQL); err != nil {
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
	config.CaptureScope = normalizeCDCYAMLCaptureScope(config.CaptureScope)
	if config.CaptureScope == domain.CDCYAMLCaptureScopeDatabase {
		config.SourceTableIDs = nil
		config.SourceTablePattern = ""
		config.RouteMode = domain.CDCYAMLRouteSameName
	} else {
		config.SourceTableIDs = normalizeCDCYAMLSourceTableIDs(config.SourceTableIDs, table.ID)
		config.SourceTablePattern = buildCDCYAMLSourceTablePattern(selectedTables)
	}
	if len(config.SourceTableIDs) > 1 || config.CaptureScope == domain.CDCYAMLCaptureScopeDatabase {
		config.RouteMode = domain.CDCYAMLRouteSameName
	}
	config.RouteMode = normalizeCDCYAMLRouteMode(config.RouteMode)
	config.SchemaEvolution = normalizeCDCYAMLSchemaEvolution(config.SchemaEvolution)
	config.IcebergFormatVersion = "2"
	config.CheckpointInterval = normalizeCDCYAMLCheckpointInterval(config.CheckpointInterval)
	if isLakehouseEndpoint(job.TargetSourceID) && config.CaptureScope == domain.CDCYAMLCaptureScopeTable {
		normalizeCDCYAMLTransformConfig(&config, table)
		config.TableTransforms = cloneCDCYAMLTableTransforms(job.CDC.TableTransforms)
	} else {
		clearCDCYAMLTransformConfig(&config)
	}
	config.UpdatedAt = now
	return &config
}

func clearCDCYAMLTransformConfig(config *domain.CDCYAMLJobConfig) {
	if config == nil {
		return
	}
	config.TransformFilterEnabled = false
	config.TransformFilter = ""
	config.TransformPrimaryKeysEnabled = false
	config.TransformPrimaryKeys = nil
	config.TransformPartitionKeysEnabled = false
	config.TransformPartitionKeys = nil
	config.TransformPartitionExpressions = nil
	config.TransformPartitionField = ""
	config.TransformPartitionSourceField = ""
	config.TableTransforms = nil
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
	config := domain.CDCYAMLJobConfig{CaptureScope: domain.CDCYAMLCaptureScopeTable}
	if job.CDCYAMLConfig != nil {
		config = *job.CDCYAMLConfig
	}
	selection, err := s.loadCDCYAMLSourceSelection(
		auth,
		job.SourceID,
		job.SourceTableID,
		job.SourceDatabase,
		config,
	)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	target, err := s.loadCDCYAMLTargetSource(auth, job.TargetSourceID)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return s.templates.BuildCDCYAML(job, selection.Source, target, selection.Tables)
	}
	tableTransforms, err := normalizeCDCYAMLTransformsForTarget(job.TargetSourceID, selection, job.CDC.TableTransforms)
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	job.CDC.TableTransforms = tableTransforms
	if job.CDCYAMLConfig != nil {
		job.CDCYAMLConfig.TableTransforms = cloneCDCYAMLTableTransforms(tableTransforms)
	}
	return s.templates.BuildCDCYAML(job, selection.Source, target, selection.Tables)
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
