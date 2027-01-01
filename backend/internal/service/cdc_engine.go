package service

import (
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const (
	cdcEngineSwitchGuidance = "不支持在编辑任务时切换 CDC 执行引擎，请新建或复制任务后选择目标引擎"
	cdcLegacyMongoYAMLText  = "该历史任务以 CDC YAML 引擎运行 MongoDB 同步，当前平台不再打包 MongoDB CDC YAML Pipeline，无法保证投递正确性。请新建 SQL 执行引擎的 CDC 任务（自动模式默认使用 SQL），不要更改存量运行任务。"
)

func normalizeCDCExecutionEngine(value domain.CDCExecutionEngine) (domain.CDCExecutionEngine, error) {
	switch domain.CDCExecutionEngine(strings.ToLower(strings.TrimSpace(string(value)))) {
	case "", domain.CDCExecutionEngineAuto:
		return domain.CDCExecutionEngineAuto, nil
	case domain.CDCExecutionEngineYAML:
		return domain.CDCExecutionEngineYAML, nil
	case domain.CDCExecutionEngineSQL:
		return domain.CDCExecutionEngineSQL, nil
	default:
		return "", errors.New("cdc.executionEngine 仅支持 auto、yaml、sql")
	}
}

func cdcEngineFromJobType(jobType domain.JobType) domain.CDCExecutionEngine {
	if normalizeJobType(jobType) == domain.JobTypeCDCYAML {
		return domain.CDCExecutionEngineYAML
	}
	return domain.CDCExecutionEngineSQL
}

// hydrateCDCExecutionEngine fills the effective engine for historical CDC
// tasks created before cdc.executionEngine existed. New tasks persist their
// selected value ("auto" or an explicit engine) and are left untouched.
func hydrateCDCExecutionEngine(job *domain.SyncJob) {
	if job == nil || job.SyncMode != domain.SyncModeCDC || !job.CDC.Enabled {
		return
	}
	if strings.TrimSpace(string(job.CDC.ExecutionEngine)) != "" {
		return
	}
	job.CDC.ExecutionEngine = cdcEngineFromJobType(job.JobType)
}

func hydrateCDCExecutionEngines(jobs []domain.SyncJob) {
	for index := range jobs {
		hydrateCDCExecutionEngine(&jobs[index])
	}
}

func isKafkaCDCSource(source domain.SourceInstance) bool {
	return source.Type == domain.SourceTypeKafka
}

// validateCDCYAMLAllowedForSource rejects manual YAML selection on sources
// whose platform runtime does not ship a CDC YAML pipeline.
func validateCDCYAMLAllowedForSource(sourceType domain.SourceType, requested domain.CDCExecutionEngine) error {
	if requested != domain.CDCExecutionEngineYAML {
		return nil
	}
	switch sourceType {
	case domain.SourceTypeMongoDB:
		return errors.New("MongoDB CDC 不支持 YAML 执行引擎，请使用 SQL 或自动模式")
	case domain.SourceTypePostgreSQL:
		return errors.New("PostgreSQL CDC 不支持 YAML 执行引擎，请使用 SQL 或自动模式")
	default:
		return nil
	}
}

func resolveCDCJobTypeForSource(sourceType domain.SourceType, requested domain.CDCExecutionEngine) (domain.JobType, error) {
	if err := validateCDCYAMLAllowedForSource(sourceType, requested); err != nil {
		return "", err
	}
	switch requested {
	case domain.CDCExecutionEngineYAML:
		if sourceType == domain.SourceTypeMySQL {
			return domain.JobTypeCDCYAML, nil
		}
	case domain.CDCExecutionEngineSQL:
		switch sourceType {
		case domain.SourceTypeMySQL, domain.SourceTypeMongoDB, domain.SourceTypePostgreSQL:
			return domain.JobTypeSQLSync, nil
		}
	case domain.CDCExecutionEngineAuto:
		switch sourceType {
		case domain.SourceTypeMySQL:
			return domain.JobTypeCDCYAML, nil
		case domain.SourceTypeMongoDB, domain.SourceTypePostgreSQL:
			return domain.JobTypeSQLSync, nil
		}
	}
	return "", fmt.Errorf("CDC 任务当前不支持源类型 %s 的 %s 执行引擎", sourceType, requested)
}

type cdcSQLSelection struct {
	SourceTableID  string
	SourceTable    string
	SourceDatabase string
	SourceTableIDs []string
	TargetTable    string
	Tables         []domain.SourceTable
}

func normalizeMongoCDCSQLSelection(
	tablesByID map[string]domain.SourceTable,
	ids []string,
	targetTable string,
	targetDatabase string,
) (cdcSQLSelection, error) {
	if len(ids) == 0 {
		return cdcSQLSelection{}, errors.New("CDC SQL 任务请选择源集合")
	}
	tables := make([]domain.SourceTable, 0, len(ids))
	seenIDs := map[string]bool{}
	databaseName := ""
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return cdcSQLSelection{}, errors.New("CDC SQL 任务的 sourceTableIds 不能包含空值")
		}
		if seenIDs[id] {
			return cdcSQLSelection{}, fmt.Errorf("CDC SQL 任务的 sourceTableIds 包含重复集合 %q", id)
		}
		seenIDs[id] = true
		table, ok := tablesByID[id]
		if !ok {
			return cdcSQLSelection{}, fmt.Errorf("CDC SQL 任务的源集合 %q 不存在或无权访问", id)
		}
		if databaseName == "" {
			databaseName = strings.TrimSpace(table.DatabaseName)
		} else if !strings.EqualFold(databaseName, strings.TrimSpace(table.DatabaseName)) {
			return cdcSQLSelection{}, fmt.Errorf("MongoDB SQL 任务当前仅支持同一源库下的多个集合")
		}
		if !mongoDBCDCCollectionHasIDPrimaryKey(primaryKeyColumns(table)) {
			return cdcSQLSelection{}, fmt.Errorf("CDC 任务需要源集合 %s 存在主键（MongoDB 为 _id），用于 Iceberg upsert", table.TableName)
		}
		if err := validateCDCYAMLTargetTableName(table.TableName); err != nil {
			return cdcSQLSelection{}, fmt.Errorf("集合 %s 不能作为合法的同名目标表：%w", table.TableName, err)
		}
		tables = append(tables, table)
	}
	if err := validateCDCYAMLSourceTableNameConflicts(tables, targetDatabase); err != nil {
		return cdcSQLSelection{}, err
	}
	targetTable = strings.TrimSpace(targetTable)
	if len(tables) > 1 {
		if targetTable != "*" {
			return cdcSQLSelection{}, errors.New("MongoDB 多集合 SQL 任务仅支持同名路由，targetTable 必须为 *")
		}
	} else {
		if targetTable == "*" {
			return cdcSQLSelection{}, errors.New("MongoDB 单集合 SQL 任务必须明确填写目标表名，不能使用 * 或整库模式")
		}
		if targetTable == "" {
			targetTable = tables[0].TableName
		}
		if err := validateCDCYAMLCustomTableName(targetTable); err != nil {
			return cdcSQLSelection{}, err
		}
	}
	return cdcSQLSelection{
		SourceTableID:  tables[0].ID,
		SourceTable:    tables[0].TableName,
		SourceDatabase: tables[0].DatabaseName,
		SourceTableIDs: append([]string(nil), ids...),
		TargetTable:    targetTable,
		Tables:         tables,
	}, nil
}

func normalizeSingleTableCDCSQLSelection(
	sourceType domain.SourceType,
	sourceTableID string,
	sourceTableIDs []string,
	targetTable string,
) (cdcSQLSelection, error) {
	ids := normalizeCDCYAMLSourceTableIDs(sourceTableIDs, "")
	if len(ids) > 1 {
		return cdcSQLSelection{}, fmt.Errorf("%s SQL 执行引擎仅支持单表 CDC，请选择单个 sourceTableId", sourceType)
	}
	if len(ids) == 1 {
		if strings.TrimSpace(sourceTableID) != "" && strings.TrimSpace(sourceTableID) != ids[0] {
			return cdcSQLSelection{}, errors.New("CDC SQL 任务的 sourceTableId 必须与 sourceTableIds 首项一致")
		}
		sourceTableID = ids[0]
	}
	sourceTableID = strings.TrimSpace(sourceTableID)
	if sourceTableID == "" {
		return cdcSQLSelection{}, errors.New("CDC SQL 任务请选择源表")
	}
	targetTable = strings.TrimSpace(targetTable)
	if targetTable == "*" {
		return cdcSQLSelection{}, fmt.Errorf("%s SQL 执行引擎仅支持单表，不能使用 targetTable=* 或整库模式", sourceType)
	}
	if targetTable == "" {
		return cdcSQLSelection{}, errors.New("CDC SQL 任务请填写目标表")
	}
	return cdcSQLSelection{
		SourceTableID:  sourceTableID,
		SourceTableIDs: []string{sourceTableID},
		TargetTable:    targetTable,
	}, nil
}

// prepareCDCSQLSelection loads the selected source tables through the
// tenant-scoped repository and validates the explicit SQL selection contract.
func (s *JobService) prepareCDCSQLSelection(
	auth AuthContext,
	source domain.SourceInstance,
	sourceTableID string,
	sourceTableIDs []string,
	targetTable string,
	targetDatabase string,
) (cdcSQLSelection, error) {
	if source.Type == domain.SourceTypeMongoDB {
		ids := make([]string, 0, len(sourceTableIDs)+1)
		if len(sourceTableIDs) > 0 {
			ids = normalizeCDCYAMLSourceTableIDs(sourceTableIDs, "")
		} else if strings.TrimSpace(sourceTableID) != "" {
			ids = []string{strings.TrimSpace(sourceTableID)}
		}
		if len(sourceTableIDs) > 0 && strings.TrimSpace(sourceTableID) != "" &&
			strings.TrimSpace(sourceTableID) != strings.TrimSpace(sourceTableIDs[0]) {
			return cdcSQLSelection{}, errors.New("CDC SQL 任务的 sourceTableId 必须与 sourceTableIds 首项一致")
		}
		if len(ids) == 0 {
			return cdcSQLSelection{}, errors.New("CDC SQL 任务请选择源集合")
		}
		tablesByID := make(map[string]domain.SourceTable, len(ids))
		for _, id := range ids {
			table, err := s.store.GetUsableTable(auth.CurrentTenantID, source.ID, id)
			if err != nil {
				return cdcSQLSelection{}, err
			}
			tablesByID[id] = table
		}
		return normalizeMongoCDCSQLSelection(tablesByID, ids, targetTable, targetDatabase)
	}
	selection, err := normalizeSingleTableCDCSQLSelection(source.Type, sourceTableID, sourceTableIDs, targetTable)
	if err != nil {
		return cdcSQLSelection{}, err
	}
	table, err := s.store.GetUsableTable(auth.CurrentTenantID, source.ID, selection.SourceTableID)
	if err != nil {
		return cdcSQLSelection{}, err
	}
	selection.SourceTable = table.TableName
	selection.SourceDatabase = table.DatabaseName
	selection.Tables = []domain.SourceTable{table}
	return selection, nil
}

func cdcYAMLInputIsPresent(input domain.CDCYAMLJobConfig) bool {
	if normalizeCDCYAMLCaptureScope(input.CaptureScope) == domain.CDCYAMLCaptureScopeDatabase {
		return true
	}
	if strings.TrimSpace(input.SourceTablePattern) != "" || len(input.SourceTableIDs) > 0 {
		return true
	}
	if input.RouteMode != "" && normalizeCDCYAMLRouteMode(input.RouteMode) != domain.CDCYAMLRouteSameName {
		return true
	}
	if strings.TrimSpace(input.ServerID) != "" || strings.TrimSpace(input.StartupTimestampMillis) != "" {
		return true
	}
	if input.TransformFilterEnabled || input.TransformPrimaryKeysEnabled || input.TransformPartitionKeysEnabled ||
		len(input.TableTransforms) > 0 || len(input.TransformPartitionExpressions) > 0 {
		return true
	}
	return false
}

func (s *JobService) applyCDCExecutionEngineOnCreate(auth AuthContext, input *CreateJobInput) error {
	if input == nil || isLakehouseEndpoint(input.SourceID) {
		return nil
	}
	explicitCDCYAML := strings.TrimSpace(string(input.JobType)) == string(domain.JobTypeCDCYAML)
	if input.SyncMode != domain.SyncModeCDC && !explicitCDCYAML {
		return nil
	}
	sourceID := strings.TrimSpace(input.SourceID)
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID)
	if err != nil {
		return err
	}
	if isKafkaCDCSource(source) {
		return nil
	}
	if source.Type != domain.SourceTypeMySQL && source.Type != domain.SourceTypeMongoDB && source.Type != domain.SourceTypePostgreSQL {
		return nil
	}
	requested, err := normalizeCDCExecutionEngine(input.CDC.ExecutionEngine)
	if err != nil {
		return err
	}
	if explicitCDCYAML && source.Type == domain.SourceTypeMongoDB &&
		(input.SQLMode == domain.SQLModeCustom || strings.TrimSpace(input.SQLOverride) != "") {
		return errors.New("原 MongoDB CDC YAML 自定义 SQL 任务不能自动转换为 SQL 执行引擎，请新建 SQL 执行引擎的 CDC 任务后重新选择集合，不要更改存量运行任务")
	}
	if source.Type == domain.SourceTypeMySQL &&
		strings.TrimSpace(string(input.JobType)) == string(domain.JobTypeSQLSync) &&
		strings.TrimSpace(string(input.CDC.ExecutionEngine)) == "" {
		requested = domain.CDCExecutionEngineSQL
	}
	jobType, err := resolveCDCJobTypeForSource(source.Type, requested)
	if err != nil {
		return err
	}
	input.CDC.ExecutionEngine = requested
	input.JobType = jobType
	if jobType != domain.JobTypeSQLSync {
		input.CDC.SourceTableIDs = nil
		if source.Type == domain.SourceTypeMySQL {
			input.allocateCDCServerID = true
		}
		return nil
	}

	if !isLakehouseEndpoint(input.TargetSourceID) {
		return errors.New("CDC SQL 执行引擎仅支持入湖同步")
	}
	if cdcYAMLInputIsPresent(input.CDCYAML) {
		if source.Type != domain.SourceTypeMongoDB || !mongoDBCDCYAMLCanSafelyConvertToSQL(*input) {
			return errors.New("CDC SQL 执行引擎不使用 cdcYaml 配置，请通过 sourceTableId、targetTable 和 cdc.sourceTableIds 明确选择；MongoDB 不支持 YAML 执行引擎，旧自定义配置请新建 SQL 任务后重新选择集合")
		}
		ids := normalizeCDCYAMLSourceTableIDs(input.CDCYAML.SourceTableIDs, "")
		if len(ids) == 1 {
			input.SourceTableID = ids[0]
		}
		if len(ids) > 0 {
			input.CDC.SourceTableIDs = ids
		}
		if len(ids) == 1 && strings.TrimSpace(input.TargetTable) == "*" {
			input.TargetTable = ""
		}
	}
	selection, err := s.prepareCDCSQLSelection(
		auth,
		source,
		input.SourceTableID,
		input.CDC.SourceTableIDs,
		input.TargetTable,
		input.TargetDatabase,
	)
	if err != nil {
		return err
	}
	input.SourceTableID = selection.SourceTableID
	if selection.SourceTable != "" {
		input.SourceTable = selection.SourceTable
	}
	if selection.SourceDatabase != "" {
		input.SourceDatabase = selection.SourceDatabase
	}
	input.CDC.SourceTableIDs = selection.SourceTableIDs
	input.TargetTable = selection.TargetTable
	if source.Type == domain.SourceTypeMySQL {
		input.allocateCDCServerID = true
	}
	return nil
}

// mongoDBCDCYAMLCanSafelyConvertToSQL allows the legacy "auto/empty engine"
// MongoDB single-collection YAML payload to run as SQL only when it carries no
// YAML-only tuning, routing or transforms that SQL would silently drop.
func mongoDBCDCYAMLCanSafelyConvertToSQL(input CreateJobInput) bool {
	cfg := input.CDCYAML
	if normalizeCDCYAMLCaptureScope(cfg.CaptureScope) != domain.CDCYAMLCaptureScopeTable {
		return false
	}
	if strings.TrimSpace(cfg.SourceTablePattern) != "" {
		return false
	}
	if route := strings.TrimSpace(string(cfg.RouteMode)); route != "" &&
		normalizeCDCYAMLRouteMode(cfg.RouteMode) != domain.CDCYAMLRouteSameName {
		return false
	}
	ids := normalizeCDCYAMLSourceTableIDs(cfg.SourceTableIDs, "")
	if len(ids) > 1 {
		return false
	}
	if len(ids) == 1 && strings.TrimSpace(input.SourceTableID) != "" &&
		strings.TrimSpace(input.SourceTableID) != ids[0] {
		return false
	}
	if strings.TrimSpace(cfg.ServerID) != "" || strings.TrimSpace(cfg.StartupTimestampMillis) != "" {
		return false
	}
	if schema := strings.TrimSpace(string(cfg.SchemaEvolution)); schema != "" &&
		normalizeCDCYAMLSchemaEvolution(cfg.SchemaEvolution) != domain.CDCYAMLSchemaEvolutionLenient {
		return false
	}
	if version := strings.TrimSpace(cfg.IcebergFormatVersion); version != "" && version != "2" {
		return false
	}
	if interval := strings.TrimSpace(cfg.CheckpointInterval); interval != "" && interval != "60s" {
		return false
	}
	if cfg.TransformFilterEnabled || strings.TrimSpace(cfg.TransformFilter) != "" ||
		cfg.TransformPrimaryKeysEnabled || len(cfg.TransformPrimaryKeys) > 0 ||
		cfg.TransformPartitionKeysEnabled || len(cfg.TransformPartitionKeys) > 0 ||
		len(cfg.TransformPartitionExpressions) > 0 ||
		strings.TrimSpace(cfg.TransformPartitionField) != "" ||
		strings.TrimSpace(cfg.TransformPartitionSourceField) != "" ||
		len(cfg.TableTransforms) > 0 {
		return false
	}
	if len(input.CDC.TableTransforms) > 0 {
		return false
	}
	return true
}

// validateCDCExecutionEngineOnUpdate prevents silent cross-engine migration of
// existing tasks. An omitted/auto field keeps the current engine; an explicit
// different engine must be created or cloned as a new task instead.
func validateCDCExecutionEngineOnUpdate(job domain.SyncJob, requestedRaw domain.CDCExecutionEngine) error {
	if job.SyncMode != domain.SyncModeCDC || !job.CDC.Enabled {
		return nil
	}
	existing := cdcEngineFromJobType(job.JobType)
	if strings.TrimSpace(string(requestedRaw)) == "" {
		return nil
	}
	requested, err := normalizeCDCExecutionEngine(requestedRaw)
	if err != nil {
		return err
	}
	if requested == domain.CDCExecutionEngineAuto {
		return nil
	}
	if requested != existing {
		return errors.New(cdcEngineSwitchGuidance)
	}
	return nil
}

func (s *JobService) applyCDCExecutionEngineOnUpdate(
	auth AuthContext,
	job domain.SyncJob,
	input *UpdateJobInput,
	sourceID string,
	sourceTableID *string,
	sourceDatabase *string,
	sourceTable *string,
) error {
	if job.SyncMode != domain.SyncModeCDC || !job.CDC.Enabled || isLakehouseEndpoint(sourceID) {
		return nil
	}
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, sourceID)
	if err != nil {
		return err
	}
	if isKafkaCDCSource(source) {
		return nil
	}
	if source.Type != domain.SourceTypeMySQL && source.Type != domain.SourceTypeMongoDB && source.Type != domain.SourceTypePostgreSQL {
		return nil
	}
	existing := cdcEngineFromJobType(job.JobType)
	if existing != domain.CDCExecutionEngineSQL {
		// YAML edits keep the persisted selection/history and never rewrite it.
		return nil
	}
	requested := input.CDC.ExecutionEngine
	if strings.TrimSpace(string(requested)) == "" {
		requested = job.CDC.ExecutionEngine
	}
	if strings.TrimSpace(string(requested)) == "" {
		requested = domain.CDCExecutionEngineSQL
	}
	normalizedEngine, err := normalizeCDCExecutionEngine(requested)
	if err != nil {
		return err
	}
	if normalizedEngine == domain.CDCExecutionEngineYAML {
		return errors.New(cdcEngineSwitchGuidance)
	}
	if normalizedEngine == domain.CDCExecutionEngineAuto && job.CDC.ExecutionEngine == "" {
		normalizedEngine = domain.CDCExecutionEngineSQL
	}
	if !isLakehouseEndpoint(input.TargetSourceID) {
		return errors.New("CDC SQL 执行引擎仅支持入湖同步")
	}
	if cdcYAMLInputIsPresent(input.CDCYAML) {
		return errors.New("CDC SQL 执行引擎不使用 cdcYaml 配置，请通过 sourceTableId、targetTable 和 cdc.sourceTableIds 明确选择")
	}
	rawIDs := input.CDC.SourceTableIDs
	if len(rawIDs) == 0 {
		if job.CDC.SourceTableIDs != nil && len(job.CDC.SourceTableIDs) > 0 && *sourceTableID == job.SourceTableID {
			rawIDs = job.CDC.SourceTableIDs
		}
	}
	targetTable := input.TargetTable
	if strings.TrimSpace(targetTable) == "" {
		targetTable = job.TargetTable
	}
	selection, err := s.prepareCDCSQLSelection(
		auth,
		source,
		*sourceTableID,
		rawIDs,
		targetTable,
		input.TargetDatabase,
	)
	if err != nil {
		return err
	}
	*sourceTableID = selection.SourceTableID
	if selection.SourceTable != "" {
		*sourceTable = selection.SourceTable
	}
	if selection.SourceDatabase != "" {
		*sourceDatabase = selection.SourceDatabase
	}
	input.CDC.SourceTableIDs = selection.SourceTableIDs
	input.CDC.ExecutionEngine = normalizedEngine
	input.TargetTable = selection.TargetTable
	return nil
}

// rejectLegacyMongoYAMLRelease blocks releasing historical MongoDB CDC YAML
// tasks whose pipeline cannot be delivered correctly. Existing running tasks
// are intentionally left untouched.
func rejectLegacyMongoYAMLRelease(job domain.SyncJob, sourceType domain.SourceType) error {
	if normalizeJobType(job.JobType) != domain.JobTypeCDCYAML || job.SyncMode != domain.SyncModeCDC {
		return nil
	}
	if sourceType == domain.SourceTypeMongoDB {
		return errors.New(cdcLegacyMongoYAMLText)
	}
	return nil
}

func (s *JobService) rejectLegacyMongoYAMLJob(auth AuthContext, job domain.SyncJob) error {
	if normalizeJobType(job.JobType) != domain.JobTypeCDCYAML || job.SyncMode != domain.SyncModeCDC {
		return nil
	}
	if isLakehouseEndpoint(job.SourceID) {
		return nil
	}
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, job.SourceID)
	if err != nil {
		return err
	}
	return rejectLegacyMongoYAMLRelease(job, source.Type)
}
