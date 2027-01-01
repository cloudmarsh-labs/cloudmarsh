package service

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

// SQLDraftInput is the payload for POST /api/v1/jobs/sql-draft.
//
// It embeds CreateJobInput so the request accepts exactly the source/target
// fields the batch job form already submits. Only the batch SQL-sync subset is
// honored: name, schedule, resources, CDC and ClickHouseSink are ignored.
// SQLOverride is parsed solely so that a non-empty value can be rejected - it
// is never forwarded into the template.
type SQLDraftInput struct {
	CreateJobInput
	// Fields optionally selects a subset of source columns. Empty/nil means
	// all source columns. Column names are matched case-insensitively and the
	// rendered SQL keeps the source table's column order.
	Fields []string `json:"fields"`
}

// SQLDraft is the read-only response of the SQL draft endpoint.
type SQLDraft struct {
	SQL string `json:"sql"`
}

// SQLDraftValidationError marks request-shape / metadata errors that the HTTP
// layer should surface as 400 instead of the generic gateway status.
type SQLDraftValidationError struct {
	Reason string
}

func (e *SQLDraftValidationError) Error() string {
	return e.Reason
}

func invalidSQLDraft(format string, args ...any) error {
	return &SQLDraftValidationError{Reason: fmt.Sprintf(format, args...)}
}

// BuildSQLDraft renders a batch sync SQL draft without persisting a job or a
// release. Tenant isolation and source/target permissions come from the
// existing store lookups used by JobService.Create (GetUsableSource /
// GetUsableTable / GetUsableTableByName) plus validateJobEndpoints.
//
// The returned SQL is the standalone body of the real batch template: managed
// bootstrap (catalog/source DDL and connection credentials) and the managed
// metadata block are stripped. The body keeps referencing the same managed
// snapshot table name, so saving it as custom SQL later (UpdateArtifacts) makes
// resolveCustomSQLSnapshotTableName rebuild a matching bootstrap and the SQL
// stays executable.
func (s *JobService) BuildSQLDraft(auth AuthContext, input SQLDraftInput) (SQLDraft, error) {
	if s == nil || s.templates == nil {
		return SQLDraft{}, errors.New("任务服务未初始化")
	}

	normalized, err := normalizeSQLDraftInput(input)
	if err != nil {
		return SQLDraft{}, err
	}
	create := normalized.CreateJobInput

	// Reuse the same endpoint validation/permission checks as job creation.
	if err := s.validateJobEndpoints(
		auth,
		domain.JobTypeSQLSync,
		// The draft previews a batch sync job, so it must keep batch endpoint
		// requirements instead of the standalone SQL blank-canvas exemption.
		domain.CreationPurposeBatch,
		create.SourceID,
		create.SourceTableID,
		create.TargetSourceID,
		create.SourceCatalog,
		create.SourceDatabase,
		create.SourceTable,
		create.TargetDatabase,
		create.TargetTable,
	); err != nil {
		return SQLDraft{}, asSQLDraftValidationError(err)
	}
	if err := s.validateSyncModeForSource(auth, create.SyncMode, create.SourceID, create.TargetSourceID); err != nil {
		return SQLDraft{}, asSQLDraftValidationError(err)
	}

	incremental, err := s.prepareSQLDraftIncremental(auth, create, normalized.Fields)
	if err != nil {
		return SQLDraft{}, err
	}

	sourceIsLakehouse := isLakehouseEndpoint(create.SourceID)

	var source domain.SourceInstance
	var table domain.SourceTable
	if !sourceIsLakehouse {
		source, err = s.store.GetUsableSource(auth.CurrentTenantID, create.SourceID)
		if err != nil {
			return SQLDraft{}, err
		}
		table, err = s.store.GetUsableTable(auth.CurrentTenantID, create.SourceID, create.SourceTableID)
		if err != nil {
			return SQLDraft{}, err
		}
		if len(table.Columns) == 0 {
			return SQLDraft{}, invalidSQLDraft("源表 %s 没有字段信息，请先在数据源页面探测源表", table.TableName)
		}
		table, err = selectSQLDraftSourceColumns(table, normalized.Fields)
		if err != nil {
			return SQLDraft{}, err
		}
		// Mirror Create: use discovered metadata rather than trusting the form.
		create.SourceDatabase = valueOrDefault(table.DatabaseName, source.DatabaseName)
		create.SourceTable = table.TableName
	}

	credentials := []domain.SourceInstance{}
	if !sourceIsLakehouse {
		credentials = append(credentials, source)
	}

	if !isLakehouseEndpoint(create.TargetSourceID) {
		target, err := s.store.GetUsableSource(auth.CurrentTenantID, create.TargetSourceID)
		if err != nil {
			return SQLDraft{}, err
		}
		targetTable, err := s.resolveClickHouseTargetTable(auth, target, create.TargetDatabase, create.TargetTable)
		if err != nil {
			return SQLDraft{}, asSQLDraftValidationError(err)
		}
		// The batch template treats the non-lakehouse endpoint as the sink and
		// renders the managed sink DDL from its discovered columns.
		source = target
		table = targetTable
		credentials = append(credentials, target)
	}

	job := domain.SyncJob{
		ID:             newSQLDraftJobID(),
		JobType:        domain.JobTypeSQLSync,
		SourceID:       create.SourceID,
		SourceTableID:  create.SourceTableID,
		SourceCatalog:  create.SourceCatalog,
		SourceDatabase: create.SourceDatabase,
		SourceTable:    create.SourceTable,
		TargetSourceID: create.TargetSourceID,
		TargetCatalog:  create.TargetCatalog,
		TargetDatabase: create.TargetDatabase,
		TargetTable:    create.TargetTable,
		SyncMode:       create.SyncMode,
		SQLMode:        domain.SQLModeTemplate,
		Incremental:    incremental,
	}

	body, err := buildSQLDraftBody(s.templates, job, source, table, credentials...)
	if err != nil {
		return SQLDraft{}, err
	}
	return SQLDraft{SQL: body}, nil
}

// normalizeSQLDraftInput enforces the supported batch subset before any store
// lookup. Everything rejected here is a client error.
func normalizeSQLDraftInput(input SQLDraftInput) (SQLDraftInput, error) {
	rawJobType := domain.JobType(strings.TrimSpace(string(input.JobType)))
	if rawJobType != "" && rawJobType != domain.JobTypeSQLSync {
		return SQLDraftInput{}, invalidSQLDraft("SQL 初稿只支持批同步任务（sql_sync），不支持 %s", rawJobType)
	}
	if strings.TrimSpace(input.SQLOverride) != "" {
		return SQLDraftInput{}, invalidSQLDraft("SQL 初稿不接受 SQLOverride，不能透传自定义 SQL")
	}
	if rawSQLMode := domain.SQLMode(strings.TrimSpace(string(input.SQLMode))); rawSQLMode != "" && rawSQLMode != domain.SQLModeTemplate {
		return SQLDraftInput{}, invalidSQLDraft("SQL 初稿只按模板生成，不接受 sqlMode=%s", rawSQLMode)
	}
	switch input.SyncMode {
	case domain.SyncModeOverwrite, domain.SyncModeIncremental:
	default:
		return SQLDraftInput{}, invalidSQLDraft("SQL 初稿只支持 overwrite 或 incremental 同步模式")
	}

	normalized := SQLDraftInput{
		CreateJobInput: normalizeCreateJobInput(input.CreateJobInput),
		Fields:         input.Fields,
	}
	create := normalized.CreateJobInput
	sourceIsLakehouse := isLakehouseEndpoint(create.SourceID)
	targetIsLakehouse := isLakehouseEndpoint(create.TargetSourceID)

	if !sourceIsLakehouse && !targetIsLakehouse {
		return SQLDraftInput{}, invalidSQLDraft("不支持外部数据库直接同步到外部数据库，请先入湖再从湖仓同步")
	}
	if sourceIsLakehouse {
		if create.SourceCatalog == "" || create.SourceDatabase == "" || create.SourceTable == "" {
			return SQLDraftInput{}, invalidSQLDraft("同步源选择湖仓时，请填写湖仓 Catalog、库和表")
		}
		if len(normalized.Fields) > 0 {
			return SQLDraftInput{}, invalidSQLDraft("湖仓源的批同步模板使用 SELECT *，暂不支持 fields 字段选择")
		}
	} else if strings.TrimSpace(create.SourceTableID) == "" {
		return SQLDraftInput{}, invalidSQLDraft("从外部数据源同步时，请选择源表")
	}
	if !targetIsLakehouse && len(normalized.Fields) > 0 {
		return SQLDraftInput{}, invalidSQLDraft("同步到 ClickHouse 的出库模板按目标表字段生成，暂不支持 fields 字段选择")
	}
	if create.TargetDatabase == "" || create.TargetTable == "" {
		return SQLDraftInput{}, invalidSQLDraft("请填写目标库和目标表")
	}
	return normalized, nil
}

// prepareSQLDraftIncremental applies the same normalization as job creation and
// additionally rejects incremental configurations that the batch template would
// otherwise silently ignore.
func (s *JobService) prepareSQLDraftIncremental(auth AuthContext, create CreateJobInput, fields []string) (domain.IncrementalConfig, error) {
	sourceIsLakehouse := isLakehouseEndpoint(create.SourceID)
	hasIncremental := create.Incremental.Enabled || len(create.Incremental.Conditions) > 0
	if sourceIsLakehouse {
		if hasIncremental {
			return domain.IncrementalConfig{}, invalidSQLDraft("湖仓源的批同步模板不支持增量条件")
		}
		return domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}, nil
	}
	if create.SyncMode != domain.SyncModeIncremental {
		if hasIncremental {
			return domain.IncrementalConfig{}, invalidSQLDraft("overwrite 模式不支持增量条件，请改用 incremental")
		}
		return domain.IncrementalConfig{Enabled: false, Conditions: []domain.IncrementalCondition{}}, nil
	}
	if len(create.Incremental.Conditions) > 0 && !create.Incremental.Enabled {
		return domain.IncrementalConfig{}, invalidSQLDraft("配置增量条件时必须设置 incremental.enabled=true")
	}

	incremental, err := s.normalizeIncrementalConfigForJob(
		auth,
		create.SyncMode,
		create.SourceID,
		create.SourceTableID,
		create.TargetSourceID,
		create.Incremental,
	)
	if err != nil {
		return domain.IncrementalConfig{}, asSQLDraftValidationError(err)
	}
	if err := validateSQLDraftIncrementalFields(incremental.Conditions, fields); err != nil {
		return domain.IncrementalConfig{}, err
	}
	return incremental, nil
}

// validateSQLDraftIncrementalFields rejects incremental predicates that the
// field selection would silently drop while rendering the WHERE clause.
func validateSQLDraftIncrementalFields(conditions []domain.IncrementalCondition, fields []string) error {
	if len(fields) == 0 || len(conditions) == 0 {
		return nil
	}
	selected := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		selected[normalizedColumnKey(field)] = struct{}{}
	}
	for _, condition := range conditions {
		if _, ok := selected[normalizedColumnKey(condition.Field)]; !ok {
			return invalidSQLDraft("增量条件字段 %q 未包含在 fields 中", condition.Field)
		}
	}
	return nil
}

// selectSQLDraftSourceColumns validates the requested source columns and keeps
// only those columns, preserving the source table order.
func selectSQLDraftSourceColumns(table domain.SourceTable, fields []string) (domain.SourceTable, error) {
	if len(fields) == 0 {
		return table, nil
	}
	if len(table.Columns) == 0 {
		return domain.SourceTable{}, invalidSQLDraft("源表 %s 没有字段信息，无法应用字段选择", table.TableName)
	}

	requested := make([]string, 0, len(fields))
	wanted := make(map[string]struct{}, len(fields))
	for _, raw := range fields {
		name := strings.TrimSpace(raw)
		if name == "" {
			return domain.SourceTable{}, invalidSQLDraft("fields 不能包含空字段名")
		}
		key := normalizedColumnKey(name)
		if _, ok := wanted[key]; ok {
			return domain.SourceTable{}, invalidSQLDraft("fields 中的字段 %q 重复", name)
		}
		wanted[key] = struct{}{}
		requested = append(requested, name)
	}

	selected := make([]domain.SourceColumn, 0, len(wanted))
	found := make(map[string]struct{}, len(wanted))
	for _, column := range table.Columns {
		key := normalizedColumnKey(column.Name)
		if _, ok := wanted[key]; !ok {
			continue
		}
		selected = append(selected, column)
		found[key] = struct{}{}
	}
	missing := make([]string, 0, len(wanted))
	for _, name := range requested {
		if _, ok := found[normalizedColumnKey(name)]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return domain.SourceTable{}, invalidSQLDraft("源表中不存在字段: %s", strings.Join(missing, ", "))
	}
	table.Columns = selected
	return table, nil
}

// buildSQLDraftBody runs the real batch template and then strips the managed
// bootstrap/metadata. It fails closed if any credential or managed statement
// survives, and verifies that the snapshot reference stays resolvable by the
// existing custom-SQL path.
func buildSQLDraftBody(templates *ArtifactTemplateService, job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, credentials ...domain.SourceInstance) (string, error) {
	if templates == nil {
		return "", errors.New("模板服务未初始化")
	}
	// Render with a value copy whose access key is replaced by a dedicated
	// non-empty sentinel. The real access key must never reach draft rendering,
	// and a legitimate identifier that happens to equal it (for example the
	// default catalog name) must not be mistaken for a leaked credential.
	draftTemplates := *templates
	draftTemplates.cfg.S3AccessKey = sqlDraftRedactedAccessKeyID
	rawSQL, err := draftTemplates.buildPrimaryArtifact(job, source, table)
	if err != nil {
		return "", asSQLDraftValidationError(err)
	}
	body := stripManagedBootstrapSQL(rawSQL)
	if strings.TrimSpace(body) == "" {
		return "", invalidSQLDraft("批同步模板没有生成可用的 SQL 正文")
	}
	if !isLakehouseEndpoint(job.SourceID) && isLakehouseEndpoint(job.TargetSourceID) {
		// The body reads from the managed snapshot table. If the identifier was
		// truncated (sqlIdentifier caps at 63 chars) or otherwise changed, saving
		// the draft as custom SQL would bootstrap a different table name.
		expected := sourceSnapshotTableName(job, table)
		if !strings.Contains(body, expected) || extractReferencedSnapshotTableName(body) != expected {
			return "", invalidSQLDraft("源表名过长导致快照表名无法被自定义 SQL 复用，请缩短源表名后重试")
		}
	}
	if err := validateSQLDraftBodySQL(body, draftTemplates.cfg, credentials...); err != nil {
		return "", err
	}
	return body, nil
}

const sqlDraftRedactedAccessKeyID = "__sql_draft_redacted_access_id__"

// validateSQLDraftBodySQL is a defense-in-depth check on top of bootstrap
// stripping: the draft response must never expose credentials or managed DDL.
func validateSQLDraftBodySQL(sql string, cfg config.Config, credentials ...domain.SourceInstance) error {
	lower := strings.ToLower(sql)
	markers := []string{
		"-- lakehouse-platform bootstrap",
		"-- lakehouse-platform metadata",
		"create catalog",
		"'password'",
		"'username'",
		"'secret-access-key'",
		"'access-key-id'",
		"'rest.auth.",
		"jdbc:",
	}
	for _, marker := range markers {
		if strings.Contains(lower, marker) {
			return errors.New("生成的 SQL 初稿仍包含连接凭据或托管引导语句，已拒绝返回")
		}
	}

	secrets := []string{cfg.AmoroPassword, cfg.S3AccessKey, cfg.S3SecretKey}
	for _, credential := range credentials {
		secrets = append(secrets, credential.Password)
	}
	for _, secret := range secrets {
		secret = strings.TrimSpace(secret)
		if len(secret) < 6 {
			continue
		}
		if strings.Contains(sql, secret) {
			return errors.New("生成的 SQL 初稿仍包含连接凭据，已拒绝返回")
		}
	}
	return nil
}

func asSQLDraftValidationError(err error) error {
	if err == nil {
		return nil
	}
	var validationErr *SQLDraftValidationError
	if errors.As(err, &validationErr) {
		return err
	}
	if strings.Contains(strings.ToLower(err.Error()), "not found") {
		return err
	}
	return &SQLDraftValidationError{Reason: err.Error()}
}

// newSQLDraftJobID builds a short, identifier-safe draft id. The id is only used
// to derive the snapshot table name and is never persisted.
func newSQLDraftJobID() string {
	return "draft_" + strconv.FormatInt(time.Now().UnixNano(), 36)
}
