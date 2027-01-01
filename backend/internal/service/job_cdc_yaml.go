package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func validateExplicitCDCYAMLCreateInput(input CreateJobInput) error {
	if strings.TrimSpace(input.SourceID) == "" || isLakehouseEndpoint(input.SourceID) {
		return errors.New("CDC 任务请选择同步源数据库实例")
	}
	if strings.TrimSpace(input.TargetSourceID) == "" {
		return errors.New("CDC 任务请选择同步目标")
	}
	if isCDCYAMLDefaultDatabase(input.SourceDatabase) {
		return errors.New("CDC 任务请选择源库，不能使用 default_database 占位值")
	}
	if isCDCYAMLDefaultDatabase(input.TargetDatabase) {
		return errors.New("CDC 任务请填写目标库，不能使用 default_database 占位值")
	}
	return nil
}

func isCDCYAMLDefaultDatabase(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || strings.EqualFold(value, "default_database")
}

func (s *JobService) normalizeCDCYAMLCreateInput(auth AuthContext, input CreateJobInput, purpose domain.CreationPurpose) (CreateJobInput, error) {
	input.JobType = domain.JobTypeCDCYAML
	input.TargetSourceID = normalizeEndpointID(input.TargetSourceID)
	input.SyncMode = domain.SyncModeCDC
	input.SQLMode = domain.SQLModeTemplate
	input.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	input.CDCYAML.CaptureScope = normalizeCDCYAMLCaptureScope(input.CDCYAML.CaptureScope)

	if strings.TrimSpace(input.Name) == "" {
		return input, errors.New("任务名不能为空")
	}
	if purpose == domain.CreationPurposeCDC {
		// A new purpose=cdc task must name its source library, target library
		// and endpoints explicitly. Do not derive them from data source
		// defaults or the old default_database placeholder.
		if isCDCYAMLDefaultDatabase(input.SourceDatabase) {
			return input, errors.New("CDC 任务请选择源库")
		}
		if isCDCYAMLDefaultDatabase(input.TargetDatabase) {
			return input, errors.New("CDC 任务请填写目标库")
		}
	}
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
	mapping, err := resolveCDCYAMLTargetMapping(
		input.TargetSourceID,
		target,
		selection,
		input.CDCYAML.RouteMode,
		input.TargetCatalog,
		input.TargetDatabase,
		input.TargetTable,
		false,
	)
	if err != nil {
		return input, err
	}
	input.TargetCatalog, input.TargetDatabase, input.TargetTable = mapping.Catalog, mapping.Database, mapping.Table
	input.CDCYAML.RouteMode = mapping.RouteMode
	input.CDCYAML.SourceTableIDs = cdcYAMLSelectionTableIDs(selection)
	if selection.Scope != domain.CDCYAMLCaptureScopeDatabase {
		if err := validateCDCYAMLTransformInput(input.CDCYAML, selection.Tables); err != nil {
			return input, err
		}
	}
	input.CDC = normalizeCDCYAMLCDCConfig(input.CDC)
	input.CDC, err = normalizeMySQLCDCConnectionOptionsForSource(selection.Source.Type, selection.Source.ConnectionOptions, input.CDC)
	if err != nil {
		return input, err
	}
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

func (s *JobService) updateCDCYAMLJob(auth AuthContext, job domain.SyncJob, input UpdateJobInput, expected *time.Time) (domain.SyncJob, error) {
	if isManualCDCYAMLJob(job) && input.ArtifactOverrides == nil {
		return s.updateManualCDCYAMLJob(auth, job, input, expected)
	}
	original := job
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
	if job.Status == domain.JobStatusDraft || artifactEditMode(input) {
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

	routeMode := configInput.RouteMode
	if strings.TrimSpace(string(routeMode)) == "" && job.CDCYAMLConfig != nil {
		// Editing an old task must not rewrite its mapping just because the
		// form omitted the route field.
		routeMode = job.CDCYAMLConfig.RouteMode
	}
	sourceTableChanged := !strings.EqualFold(strings.TrimSpace(selection.anchorTable().TableName), strings.TrimSpace(job.SourceTable))
	preserveLegacyTargetTable := !sourceTableChanged &&
		(strings.TrimSpace(string(input.CDCYAML.RouteMode)) == "" ||
			(strings.TrimSpace(input.TargetTable) != "" &&
				strings.TrimSpace(input.TargetTable) == strings.TrimSpace(job.TargetTable)))
	targetCatalogInput := valueOrDefault(strings.TrimSpace(input.TargetCatalog), job.TargetCatalog)
	targetDatabaseInput := valueOrDefault(strings.TrimSpace(input.TargetDatabase), job.TargetDatabase)
	targetTableInput := valueOrDefault(strings.TrimSpace(input.TargetTable), job.TargetTable)
	mapping, err := resolveCDCYAMLTargetMapping(
		targetSourceID,
		target,
		selection,
		routeMode,
		targetCatalogInput,
		targetDatabaseInput,
		targetTableInput,
		preserveLegacyTargetTable,
	)
	if err != nil {
		return domain.SyncJob{}, err
	}
	configInput.RouteMode = mapping.RouteMode
	if job.CDCYAMLConfig != nil {
		if configInput.SchemaEvolution == "" {
			configInput.SchemaEvolution = job.CDCYAMLConfig.SchemaEvolution
		}
		if strings.TrimSpace(configInput.IcebergFormatVersion) == "" {
			configInput.IcebergFormatVersion = job.CDCYAMLConfig.IcebergFormatVersion
		}
		if strings.TrimSpace(configInput.CheckpointInterval) == "" {
			configInput.CheckpointInterval = job.CDCYAMLConfig.CheckpointInterval
		}
	}

	cdcInput := input.CDC
	if cdcInput.StartupMode == "" {
		cdcInput.StartupMode = job.CDC.StartupMode
	}
	if cdcInput.StartupMode == job.CDC.StartupMode {
		if cdcInput.StartupTimestampMillis == "" {
			cdcInput.StartupTimestampMillis = job.CDC.StartupTimestampMillis
		}
		if cdcInput.StartupOffsetFile == "" {
			cdcInput.StartupOffsetFile = job.CDC.StartupOffsetFile
		}
		if cdcInput.StartupOffsetPos == "" {
			cdcInput.StartupOffsetPos = job.CDC.StartupOffsetPos
		}
	}
	if cdcInput.UpgradeMode == "" {
		cdcInput.UpgradeMode = job.CDC.UpgradeMode
	}
	if selection.Scope != domain.CDCYAMLCaptureScopeDatabase {
		if err := validateCDCYAMLTransformInput(configInput, selection.Tables); err != nil {
			return domain.SyncJob{}, err
		}
	}
	cdc := normalizeCDCYAMLCDCConfigForUpdate(cdcInput)
	cdc, err = normalizeMySQLCDCConnectionOptionsForSource(selection.Source.Type, selection.Source.ConnectionOptions, cdc)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if strings.TrimSpace(string(cdc.ExecutionEngine)) == "" {
		cdc.ExecutionEngine = job.CDC.ExecutionEngine
	}
	cdc.SourceTableIDs = nil
	requestedTransforms := configInput.TableTransforms
	if requestedTransforms == nil {
		requestedTransforms = job.CDC.TableTransforms
		if requestedTransforms == nil && job.CDCYAMLConfig != nil {
			requestedTransforms = legacyCDCYAMLTableTransforms(*job.CDCYAMLConfig)
		}
		if artifactEditMode(input) {
			requestedTransforms = inheritedCDCYAMLTableTransforms(
				requestedTransforms,
				strings.TrimSpace(sourceID) == strings.TrimSpace(job.SourceID),
				selection.Tables,
			)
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
	now := jobUpdatedAtNow()
	sourceTableID, normalizedSourceDatabase, sourceTable := cdcYAMLSourceJobFields(selection)
	job.JobType = domain.JobTypeCDCYAML
	job.Name = strings.TrimSpace(input.Name)
	job.SourceID = sourceID
	job.SourceTableID = sourceTableID
	job.SourceCatalog = ""
	job.SourceDatabase = normalizedSourceDatabase
	job.SourceTable = sourceTable
	job.TargetSourceID = targetSourceID
	job.TargetCatalog = mapping.Catalog
	job.TargetDatabase = mapping.Database
	job.TargetTable = mapping.Table
	job.SyncMode = domain.SyncModeCDC
	job.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	job.Resources = normalizeCDCYAMLResources(input.Resources, job.Resources)
	s.applyCDCYAMLComponentMetrics(&job)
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
	if artifactEditMode(input) {
		if err := s.applyArtifactOverrides(&job, original, input); err != nil {
			return domain.SyncJob{}, err
		}
		if err := s.validateJointArtifactEdit(auth, job); err != nil {
			return domain.SyncJob{}, err
		}
	}
	var updateErr error
	if expected == nil {
		updateErr = s.store.UpdateCDCYAMLJob(job, selection.Source.Type == domain.SourceTypeMySQL)
	} else {
		updateErr = s.store.UpdateCDCYAMLJobIfUnchanged(job, selection.Source.Type == domain.SourceTypeMySQL, *expected)
		if errors.Is(updateErr, store.ErrJobVersionConflict) {
			updateErr = errJobVersionConflict
		}
	}
	if updateErr != nil {
		return domain.SyncJob{}, updateErr
	}
	rebuildLineageBestEffort(s.lineage, auth, job, "")
	attachCDCYAMLTableTransforms(&job)
	return job, nil
}

// inheritedCDCYAMLTableTransforms keeps only saved table rules that still
// belong to the selected source and selected tables. Migrating a task to a
// different table or source must not move old per-table rules onto the new
// selection; explicit submitted rules are still validated normally.
func inheritedCDCYAMLTableTransforms(
	transforms []domain.CDCYAMLTableTransform,
	sameSource bool,
	tables []domain.SourceTable,
) []domain.CDCYAMLTableTransform {
	if !sameSource || len(transforms) == 0 {
		return nil
	}
	selected := make(map[string]bool, len(tables))
	for _, table := range tables {
		selected[table.ID] = true
	}
	result := make([]domain.CDCYAMLTableTransform, 0, len(transforms))
	for _, transform := range transforms {
		if selected[strings.TrimSpace(transform.SourceTableID)] {
			result = append(result, transform)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return cloneCDCYAMLTableTransforms(result)
}

func isManualCDCYAMLJob(job domain.SyncJob) bool {
	return job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != ""
}

func (s *JobService) updateManualCDCYAMLJob(auth AuthContext, job domain.SyncJob, input UpdateJobInput, expected *time.Time) (domain.SyncJob, error) {
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, job.SourceID)
	if err != nil {
		return domain.SyncJob{}, err
	}

	storedConfig := domain.CDCYAMLJobConfig{CaptureScope: domain.CDCYAMLCaptureScopeTable}
	if job.CDCYAMLConfig != nil {
		storedConfig = *job.CDCYAMLConfig
		storedConfig.SourceTableIDs = append([]string(nil), job.CDCYAMLConfig.SourceTableIDs...)
		storedConfig.TransformPrimaryKeys = append([]string(nil), job.CDCYAMLConfig.TransformPrimaryKeys...)
		storedConfig.TransformPartitionKeys = append([]string(nil), job.CDCYAMLConfig.TransformPartitionKeys...)
		storedConfig.TransformPartitionExpressions = append([]domain.CDCYAMLPartitionExpr(nil), job.CDCYAMLConfig.TransformPartitionExpressions...)
		storedConfig.TableTransforms = cloneCDCYAMLTableTransforms(job.CDCYAMLConfig.TableTransforms)
	}

	cdcInput := input.CDC
	if cdcInput.StartupMode == "" {
		cdcInput.StartupMode = job.CDC.StartupMode
	}
	if cdcInput.StartupMode == job.CDC.StartupMode {
		if cdcInput.StartupTimestampMillis == "" {
			cdcInput.StartupTimestampMillis = job.CDC.StartupTimestampMillis
		}
		if cdcInput.StartupOffsetFile == "" {
			cdcInput.StartupOffsetFile = job.CDC.StartupOffsetFile
		}
		if cdcInput.StartupOffsetPos == "" {
			cdcInput.StartupOffsetPos = job.CDC.StartupOffsetPos
		}
	}
	if cdcInput.UpgradeMode == "" {
		cdcInput.UpgradeMode = job.CDC.UpgradeMode
	}
	cdc := normalizeCDCYAMLCDCConfigForUpdate(cdcInput)
	cdc, err = normalizeMySQLCDCConnectionOptionsForSource(source.Type, source.ConnectionOptions, cdc)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if strings.TrimSpace(string(cdc.ExecutionEngine)) == "" {
		cdc.ExecutionEngine = job.CDC.ExecutionEngine
	}
	cdc.SourceTableIDs = nil
	if source.Type == domain.SourceTypeMySQL {
		if cdc.ServerID == "" {
			cdc.ServerID = job.CDC.ServerID
			if cdc.ServerID == "" {
				cdc.ServerID = storedConfig.ServerID
			}
		}
	} else {
		cdc.ServerID = ""
		cdc.ServerTimeZone = ""
	}
	storedTransforms := job.CDC.TableTransforms
	if len(storedTransforms) == 0 && job.CDCYAMLConfig != nil {
		storedTransforms = job.CDCYAMLConfig.TableTransforms
		if len(storedTransforms) == 0 {
			storedTransforms = legacyCDCYAMLTableTransforms(*job.CDCYAMLConfig)
		}
	}
	cdc.TableTransforms = cloneCDCYAMLTableTransforms(storedTransforms)
	if err := validateCDCStartupConfig(source.Type, cdc); err != nil {
		return domain.SyncJob{}, err
	}

	now := jobUpdatedAtNow()
	config := storedConfig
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
	config.ServerID = cdc.ServerID
	if strings.TrimSpace(string(input.CDCYAML.SchemaEvolution)) != "" {
		config.SchemaEvolution = input.CDCYAML.SchemaEvolution
	}
	if strings.TrimSpace(input.CDCYAML.IcebergFormatVersion) != "" {
		config.IcebergFormatVersion = input.CDCYAML.IcebergFormatVersion
	}
	if strings.TrimSpace(input.CDCYAML.CheckpointInterval) != "" {
		config.CheckpointInterval = input.CDCYAML.CheckpointInterval
	}
	config.SchemaEvolution = normalizeCDCYAMLSchemaEvolution(config.SchemaEvolution)
	config.IcebergFormatVersion = "2"
	config.CheckpointInterval = normalizeCDCYAMLCheckpointInterval(config.CheckpointInterval)
	config.RouteMode = normalizeCDCYAMLRouteMode(config.RouteMode)
	config.TableTransforms = cloneCDCYAMLTableTransforms(storedTransforms)
	config.UpdatedAt = now

	job.JobType = domain.JobTypeCDCYAML
	job.Name = strings.TrimSpace(input.Name)
	job.SyncMode = domain.SyncModeCDC
	job.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	job.Resources = normalizeCDCYAMLResources(input.Resources, job.Resources)
	s.applyCDCYAMLComponentMetrics(&job)
	job.Incremental = domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}
	job.CDC = cdc
	job.CDCYAMLConfig = &config
	job.UpdatedAt = now

	if job.Name == "" {
		return domain.SyncJob{}, errors.New("任务名不能为空")
	}
	if err := validateSchedule(job.Schedule); err != nil {
		return domain.SyncJob{}, err
	}
	var updateErr error
	if expected == nil {
		updateErr = s.store.UpdateCDCYAMLJob(job, source.Type == domain.SourceTypeMySQL)
	} else {
		updateErr = s.store.UpdateCDCYAMLJobIfUnchanged(job, source.Type == domain.SourceTypeMySQL, *expected)
		if errors.Is(updateErr, store.ErrJobVersionConflict) {
			updateErr = errJobVersionConflict
		}
	}
	if updateErr != nil {
		return domain.SyncJob{}, updateErr
	}
	rebuildLineageBestEffort(s.lineage, auth, job, "")
	attachCDCYAMLTableTransforms(&job)
	return job, nil
}

func normalizeCDCYAMLCDCConfig(input domain.CDCConfig) domain.CDCConfig {
	return normalizeCDCYAMLCDCConfigWithUpgradeDefault(input, domain.CDCUpgradeModeLastState)
}

func normalizeCDCYAMLCDCConfigForUpdate(input domain.CDCConfig) domain.CDCConfig {
	// Existing tasks used "savepoint" as the implicit default. Keep that
	// fallback when an old task has no persisted upgrade mode; explicit
	// savepoint/last-state/stateless values are carried over untouched.
	return normalizeCDCYAMLCDCConfigWithUpgradeDefault(input, domain.CDCUpgradeModeSavepoint)
}

func normalizeCDCYAMLCDCConfigWithUpgradeDefault(input domain.CDCConfig, defaultUpgrade domain.CDCUpgradeMode) domain.CDCConfig {
	tableTransforms := cloneCDCYAMLTableTransforms(input.TableTransforms)
	upgradeMode := strings.TrimSpace(string(input.UpgradeMode))
	if input.StartupMode == "" {
		input.StartupMode = domain.CDCStartupModeInitial
	}
	input = normalizeCDCConfig(input)
	if upgradeMode == "" {
		input.UpgradeMode = normalizeCDCUpgradeMode(defaultUpgrade)
	}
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

func validateCDCYAMLTransformInput(config domain.CDCYAMLJobConfig, tables []domain.SourceTable) error {
	table := domain.SourceTable{}
	if len(tables) > 0 {
		table = tables[0]
	}

	derivedFields := make([]string, 0, len(config.TransformPartitionExpressions))
	for _, expression := range config.TransformPartitionExpressions {
		field := strings.TrimSpace(expression.Field)
		sql := strings.TrimSpace(expression.Expression)
		if field == "" && sql == "" {
			continue
		}
		if field == "" || sql == "" {
			return errors.New("CDC 任务的分区表达式需要同时填写输出字段和表达式")
		}
		if normalizeGeneratedTransformField(field) == "" {
			return fmt.Errorf("CDC 任务的分区输出字段 %q 不合法", field)
		}
		derivedFields = append(derivedFields, field)
	}

	if config.TransformFilterEnabled && strings.TrimSpace(config.TransformFilter) == "" {
		return errors.New("启用 CDC 任务过滤条件后需要填写过滤表达式")
	}
	if config.TransformPrimaryKeysEnabled {
		if len(config.TransformPrimaryKeys) == 0 {
			return errors.New("启用 CDC 任务自定义唯一键后至少需要选择一个字段")
		}
		for _, field := range config.TransformPrimaryKeys {
			if !cdcYAMLTransformFieldExists(field, table, derivedFields) {
				return fmt.Errorf("CDC 任务自定义唯一键字段 %q 不存在", strings.TrimSpace(field))
			}
		}
	}
	if config.TransformPartitionKeysEnabled {
		usesLegacySourceField := len(config.TransformPartitionKeys) == 0 && len(derivedFields) == 0
		if usesLegacySourceField && strings.TrimSpace(config.TransformPartitionSourceField) == "" {
			return errors.New("启用 CDC 任务分区后至少需要选择一个分区字段或配置分区表达式")
		}
		for _, field := range config.TransformPartitionKeys {
			if !cdcYAMLTransformFieldExists(field, table, derivedFields) {
				return fmt.Errorf("CDC 任务分区字段 %q 不存在", strings.TrimSpace(field))
			}
		}
		if usesLegacySourceField &&
			strings.TrimSpace(config.TransformPartitionSourceField) != "" &&
			normalizeSourceTransformField(config.TransformPartitionSourceField, table) == "" {
			return fmt.Errorf("CDC 任务分区源字段 %q 不存在", strings.TrimSpace(config.TransformPartitionSourceField))
		}
	}
	return nil
}

func cdcYAMLTransformFieldExists(value string, table domain.SourceTable, derivedFields []string) bool {
	if normalizeSourceTransformField(value, table) != "" {
		return true
	}
	return normalizeDerivedTransformField(value, derivedFields) != ""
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
	case domain.CDCYAMLRouteDatabasePrefix, domain.CDCYAMLRouteCustomTable, domain.CDCYAMLRouteCustom:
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
	routeMode := domain.CDCYAMLRouteSameName
	if job.CDCYAMLConfig != nil {
		routeMode = job.CDCYAMLConfig.RouteMode
	}
	// Preview/release must reject the same mapping conflicts create/update
	// reject, including tasks persisted before this validation existed.
	if _, err := resolveCDCYAMLTargetMapping(
		job.TargetSourceID,
		target,
		selection,
		routeMode,
		job.TargetCatalog,
		job.TargetDatabase,
		job.TargetTable,
		true,
	); err != nil {
		return domain.ArtifactPreview{}, err
	}
	requestedTransforms := job.CDC.TableTransforms
	if requestedTransforms == nil && job.CDCYAMLConfig != nil {
		// Get() moves persisted transforms from CDC to CDCYAMLConfig; use the
		// same saved rules for preview, publish and detail instead of silently
		// rendering without them.
		requestedTransforms = job.CDCYAMLConfig.TableTransforms
	}
	tableTransforms, err := normalizeCDCYAMLTransformsForTarget(job.TargetSourceID, selection, requestedTransforms)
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
		resources.TaskManagerMemory = "1280m"
	}
	if resources.TaskManagerReplicas < 1 {
		resources.TaskManagerReplicas = 1
	}
	if resources.Parallelism < 1 {
		resources.Parallelism = 1
	}
	return resources
}

// CDC YAML defaults apply only to missing memory; edits inherit saved values.
func normalizeCDCYAMLResources(resources, previous domain.ResourceSpec) domain.ResourceSpec {
	if strings.TrimSpace(resources.JobManagerMemory) == "" {
		resources.JobManagerMemory = defaultString(strings.TrimSpace(previous.JobManagerMemory), "1024m")
	}
	if strings.TrimSpace(resources.TaskManagerMemory) == "" {
		resources.TaskManagerMemory = defaultString(strings.TrimSpace(previous.TaskManagerMemory), "2048m")
	}
	return normalizeResourceSpec(resources)
}
