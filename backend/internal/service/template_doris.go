package service

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const (
	defaultDorisIncrementalLookbackHours = 24
	defaultDorisCompletionMarginMinutes  = 30
)

func (s *ArtifactTemplateService) buildLakehouseToDorisSQL(job domain.SyncJob) (string, error) {
	return s.buildLakehouseToDorisSQLForSnapshot(job, "")
}

func (s *ArtifactTemplateService) buildLakehouseToDorisSQLForSnapshot(job domain.SyncJob, snapshotID string) (string, error) {
	if job.SQLMode == domain.SQLModeCustom {
		return stripManagedBootstrapSQL(strings.TrimSpace(job.SQLOverride)), nil
	}
	if err := validateDorisSyncConfig(job); err != nil {
		return "", err
	}
	if job.SyncMode == domain.SyncModeIncremental && len(job.DorisSink.Endpoints) == 0 && !job.DorisSink.MultiEndpointEnabled {
		if err := validateDorisIncrementalSourceColumn(job); err != nil {
			return "", err
		}
		if err := validateDorisIncrementalTargetColumn(job); err != nil {
			return "", err
		}
	}
	userSQL := strings.TrimSpace(job.SQLOverride)
	if userSQL == "" {
		userSQL = s.buildGeneratedLakehouseToDorisUserSQL(job)
	}
	if job.SQLMode == domain.SQLModeTemplate && job.DorisSink.MultiEndpointEnabled {
		return s.buildMultiEndpointDorisSQL(job, snapshotID), nil
	}
	if !shouldInjectManagedBootstrap(userSQL) || isSelfManagedCustomSQL(userSQL, job.SourceCatalog) {
		return userSQL, nil
	}
	if job.SQLMode == domain.SQLModeTemplate {
		dorisSQL, err := s.buildManagedDorisSinkSQL(job, userSQL, snapshotID)
		if err != nil {
			return "", err
		}
		return dorisSQL, nil
	}
	userSQL = dorisSourceSnapshotSQL(userSQL, job, snapshotID)

	sections := []string{
		s.buildManagedCatalogBootstrapSQLForCatalog(job.SourceCatalog),
	}
	if contextSection := buildManagedLakehouseSourceContextSectionIfMissing(userSQL, job.SourceCatalog, job.SourceDatabase); contextSection != "" {
		sections = append(sections, contextSection)
	}
	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	if bootstrapSQL == "" {
		return userSQL, nil
	}
	return bootstrapSQL + "\n\n" + userSQL, nil
}

func (s *ArtifactTemplateService) buildGeneratedLakehouseToDorisUserSQL(job domain.SyncJob) string {
	// buildManagedDorisSinkSQL compiles these endpoint INSERTs into one
	// positional staging table, regardless of endpoint order.
	if job.DorisSink.MultiEndpointEnabled {
		return ""
	}
	endpoints := dorisSyncEndpoints(job)
	if len(endpoints) == 0 {
		return ""
	}
	statements := make([]string, 0, len(endpoints))
	for index, endpoint := range endpoints {
		if index > 0 {
			if err := compatibleDorisEndpointColumns(endpoints[0], endpoint); err != nil {
				return ""
			}
		}
		statements = append(statements, buildGeneratedDorisEndpointSQL(job, endpoint))
	}
	return strings.Join(statements, "\n")
}

func buildGeneratedDorisEndpointSQL(job domain.SyncJob, endpoint domain.DorisSyncEndpoint) string {
	sourcePath := quoteLakehousePath(endpoint.SourceCatalog, endpoint.SourceDatabase, endpoint.SourceTable)
	incrementalField := strings.TrimSpace(endpoint.IncrementalField)
	selectColumns := "*"
	if job.SyncMode == domain.SyncModeIncremental && incrementalField != "" {
		// Delete is the Doris Unique Key model's equivalent of an upsert.
		// Stream Load receives fields in the order configured for this endpoint.
		quotedColumns := make([]string, 0)
		for _, name := range dorisColumnNames(endpoint.ColumnsSQL) {
			quotedColumns = append(quotedColumns, quoteColumn(name))
		}
		if len(quotedColumns) > 0 {
			selectColumns = strings.Join(quotedColumns, ", ")
		}
	}
	if job.SyncMode != domain.SyncModeIncremental || incrementalField == "" {
		return fmt.Sprintf(`INSERT INTO %s
SELECT %s
FROM %s;`, dorisTargetPath(job), selectColumns, sourcePath)
	}

	lookbackHours := dorisLookbackHours(job)
	field := quoteColumn(incrementalField)
	// The CronJob freezes the window in the runtime annotation. It must remain
	// fixed while the one-shot batch starts because CURRENT_TIMESTAMP is evaluated
	// when Flink optimizes the SQL, which can be later than the scheduled trigger.
	return fmt.Sprintf(`-- Doris incremental: update window, %d-hour lookback; target table must use a Unique Key or Duplicate Key model.
INSERT INTO %s
SELECT %s
FROM %s
WHERE %s >= TIMESTAMP '${WINDOW_START}'
  AND %s < TIMESTAMP '${WINDOW_END}';`, lookbackHours, dorisTargetPath(job), selectColumns, sourcePath, field, field)
}

// dorisSyncEndpoints keeps tasks created before the endpoint list existed on
// their original, top-level source configuration.
func dorisProjectionKey(columnsSQL string) string {
	names := dorisColumnNames(columnsSQL)
	for index := range names {
		names[index] = strings.ToLower(names[index])
	}
	return strings.Join(names, "\x00")
}

func dorisSyncEndpoints(job domain.SyncJob) []domain.DorisSyncEndpoint {
	if len(job.DorisSink.Endpoints) > 0 || job.DorisSink.MultiEndpointEnabled {
		return job.DorisSink.Endpoints
	}
	if strings.TrimSpace(job.SourceDatabase) == "" || strings.TrimSpace(job.SourceTable) == "" {
		return nil
	}
	return []domain.DorisSyncEndpoint{{
		SourceCatalog:    valueOrDefault(strings.TrimSpace(job.SourceCatalog), "lakehouse"),
		SourceDatabase:   strings.TrimSpace(job.SourceDatabase),
		SourceTable:      strings.TrimSpace(job.SourceTable),
		IncrementalField: strings.TrimSpace(job.DorisSink.IncrementalField),
		ColumnsSQL:       strings.TrimSpace(job.DorisSink.ColumnsSQL),
	}}
}

// Doris Stream Load uses one record schema per window. Combined endpoints must
// therefore use disjoint sets of source column names while still loading into
// the same Doris table.
func compatibleDorisEndpointColumns(first, next domain.DorisSyncEndpoint) error {
	firstColumns := dorisColumnNames(first.ColumnsSQL)
	for _, name := range dorisColumnNames(next.ColumnsSQL) {
		for _, existing := range firstColumns {
			if normalizedColumnKey(name) == normalizedColumnKey(existing) {
				return fmt.Errorf("额外端不能与第 1 端同时写入 %q；Stream Load 单次 schema 无法表达两端的同名列", name)
			}
		}
	}
	return nil
}

func normalizeDorisSyncEndpoints(enabled bool, endpoints []domain.DorisSyncEndpoint) ([]domain.DorisSyncEndpoint, error) {
	if !enabled {
		return nil, nil
	}
	if len(endpoints) == 0 {
		return nil, errors.New("Doris 多端同步至少需要一端")
	}
	normalized := make([]domain.DorisSyncEndpoint, 0, len(endpoints))
	seen := make(map[string]struct{}, len(endpoints))
	for index, endpoint := range endpoints {
		endpoint.Name = strings.TrimSpace(endpoint.Name)
		endpoint.SourceCatalog = valueOrDefault(strings.TrimSpace(endpoint.SourceCatalog), "lakehouse")
		endpoint.SourceDatabase = strings.TrimSpace(endpoint.SourceDatabase)
		endpoint.SourceTable = strings.TrimSpace(endpoint.SourceTable)
		endpoint.IncrementalField = strings.TrimSpace(endpoint.IncrementalField)
		endpoint.ColumnsSQL = strings.TrimSpace(endpoint.ColumnsSQL)
		if !strings.EqualFold(endpoint.SourceCatalog, lakehouseFlinkCatalogName) {
			return nil, fmt.Errorf("Doris 第 %d 端仅支持湖仓 Catalog %q", index+1, lakehouseFlinkCatalogName)
		}
		if endpoint.SourceDatabase == "" || endpoint.SourceTable == "" {
			return nil, fmt.Errorf("Doris 第 %d 端请选择湖仓库和表", index+1)
		}
		key := strings.ToLower(strings.Join([]string{endpoint.SourceCatalog, endpoint.SourceDatabase, endpoint.SourceTable}, "\x00"))
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("Doris 第 %d 端与前面的源表重复", index+1)
		}
		seen[key] = struct{}{}
		if endpoint.ColumnsSQL == "" {
			return nil, fmt.Errorf("Doris 第 %d 端请填写 Stream Load 字段顺序", index+1)
		}
		normalized = append(normalized, endpoint)
	}
	return normalized, nil
}

// Use the first endpoint as the job's display and compatibility source. The
// full endpoint list remains the authoritative configuration.
func applyFirstDorisEndpoint(job *domain.SyncJob) {
	if job == nil {
		return
	}
	if len(job.DorisSink.Endpoints) == 0 {
		if job.DorisSink.MultiEndpointEnabled {
			job.SourceCatalog = valueOrDefault(strings.TrimSpace(job.SourceCatalog), "lakehouse")
			job.SourceDatabase = ""
			job.SourceTable = ""
			job.DorisSink.IncrementalField = ""
			job.DorisSink.ColumnsSQL = ""
		}
		return
	}
	first := job.DorisSink.Endpoints[0]
	job.SourceCatalog = first.SourceCatalog
	job.SourceDatabase = first.SourceDatabase
	job.SourceTable = first.SourceTable
	job.DorisSink.IncrementalField = first.IncrementalField
	job.DorisSink.ColumnsSQL = first.ColumnsSQL
}

func validateDorisEndpointColumns(syncMode domain.SyncMode, endpoint domain.DorisSyncEndpoint) error {
	if err := validateDorisColumnDefinitions(endpoint.ColumnsSQL); err != nil {
		return err
	}
	if syncMode != domain.SyncModeIncremental {
		return nil
	}
	if strings.TrimSpace(endpoint.IncrementalField) == "" {
		return errors.New("增量同步必须指定增量字段")
	}
	if err := validateDorisIncrementalColumnsSQL(endpoint.IncrementalField, endpoint.ColumnsSQL); err != nil {
		return err
	}
	field := strings.TrimSpace(endpoint.IncrementalField)
	columnSQL, ok := dorisColumnDefinition(endpoint.ColumnsSQL, field)
	if !ok {
		return fmt.Errorf("增量字段 %q 必须包含在 Stream Load 字段中", field)
	}
	if !isDorisTemporalType(normalizeAccelerationIcebergType(columnSQL)) {
		return fmt.Errorf("增量字段 %q 必须是 Date 或 Timestamp 类型", field)
	}
	return nil
}

func dorisSourceSnapshotSQL(sql string, job domain.SyncJob, snapshotID string) string {
	snapshotID = strings.TrimSpace(snapshotID)
	if snapshotID == "" {
		return sql
	}
	if _, err := strconv.ParseInt(snapshotID, 10, 64); err != nil {
		return sql
	}
	sourcePath := quoteLakehousePath(job.SourceCatalog, job.SourceDatabase, job.SourceTable)
	tableName := strings.TrimSuffix(strings.TrimPrefix(quoteColumn(job.SourceTable), "`"), "`")
	target := "`" + tableName + "` FOR SYSTEM_TIME AS OF " + snapshotID
	sql = strings.Replace(sql, sourcePath, target, 1)
	return strings.Replace(sql, "FROM "+sourcePath, "FROM "+target, 1)
}

func dorisTargetPath(job domain.SyncJob) string {
	return fmt.Sprintf("`%s`.`%s`", escapeDorisIdentifier(job.TargetDatabase), escapeDorisIdentifier(job.TargetTable))
}

func escapeDorisIdentifier(value string) string {
	return strings.ReplaceAll(value, "`", "``")
}

func validateDorisEndpointProjections(job domain.SyncJob) error {
	if len(job.DorisSink.Endpoints) == 0 && !job.DorisSink.MultiEndpointEnabled {
		return nil
	}
	if len(job.DorisSink.Endpoints) == 0 {
		return errors.New("Doris 多端同步至少需要一端")
	}
	seenColumns := make(map[string]string, len(job.DorisSink.Endpoints))
	for index, endpoint := range job.DorisSink.Endpoints {
		if err := validateDorisEndpointColumns(job.SyncMode, endpoint); err != nil {
			return fmt.Errorf("Doris 第 %d 端（%s.%s）配置无效: %w", index+1, endpoint.SourceDatabase, endpoint.SourceTable, err)
		}
		if job.SyncMode == domain.SyncModeIncremental {
			for previous := 0; previous < index; previous++ {
				if err := compatibleDorisEndpointColumns(job.DorisSink.Endpoints[previous], endpoint); err != nil {
					return fmt.Errorf("Doris 第 %d 端: %w", index+1, err)
				}
			}
		}
		if job.SyncMode == domain.SyncModeIncremental {
			key := dorisProjectionKey(endpoint.ColumnsSQL)
			if previous, exists := seenColumns[key]; exists {
				return fmt.Errorf("Doris 第 %d 端的字段顺序与%s相同；多端同步到同一目标表时必须使用不同的列映射", index+1, previous)
			}
			seenColumns[key] = fmt.Sprintf("第 %d 端", index+1)
		}
	}
	return nil
}

func validateDorisSyncConfig(job domain.SyncJob) error {
	if err := validateDorisEndpointProjections(job); err != nil {
		return err
	}
	if len(job.DorisSink.Endpoints) > 0 || job.DorisSink.MultiEndpointEnabled {
		return nil
	}
	if strings.TrimSpace(job.DorisSink.ColumnsSQL) == "" {
		return errors.New("Doris 同步任务请填写 Stream Load 字段顺序")
	}
	if len(dorisColumnNames(job.DorisSink.ColumnsSQL)) == 0 {
		return errors.New("Doris 同步任务请填写有效的 Stream Load 字段")
	}
	if job.SyncMode == domain.SyncModeIncremental {
		field := strings.TrimSpace(job.DorisSink.IncrementalField)
		if field == "" {
			return errors.New("Doris 增量同步必须指定增量字段")
		}
		return validateDorisIncrementalColumnsSQL(field, job.DorisSink.ColumnsSQL)
	}
	return nil
}

func validateDorisIncrementalSourceColumn(job domain.SyncJob) error {
	return validateDorisSourceColumn(job, "source")
}

func validateDorisIncrementalTargetColumn(job domain.SyncJob) error {
	return validateDorisSourceColumn(job, "target")
}

func validateDorisSourceColumn(job domain.SyncJob, layer string) error {
	field := strings.TrimSpace(job.DorisSink.IncrementalField)
	sourceColumn, ok := dorisColumnDefinition(strings.TrimSpace(job.DorisSink.ColumnsSQL), field)
	if !ok {
		return fmt.Errorf("Doris 增量字段 %q 必须包含在 Stream Load 字段中", field)
	}
	typeName := normalizeAccelerationIcebergType(sourceColumn)
	if layer == "target" {
		if !isDorisTemporalType(mappedDorisSourceType(typeName)) {
			return fmt.Errorf("Doris 增量字段 %q 的目标类型 %q 必须是 Date 或 DateTime（源 TIMESTAMP 字段也可映射为 DATETIME）", field, sourceColumn)
		}
		return nil
	}
	if isDorisTemporalType(typeName) {
		return nil
	}
	return fmt.Errorf("Doris 周期增量请选择源表非空的时间字段（如 updated_at）；字段 %q 的类型为 %q，普通数值或字符串字段无法发现历史记录更新，请改用业务时间字段或全量覆盖", field, sourceColumn)
}

func mappedDorisSourceType(typeName string) string {
	switch typeName {
	case "date", "datev2":
		return "date"
	case "datetime":
		return "datetime"
	}
	if strings.HasPrefix(typeName, "datetime") {
		return "datetime"
	}
	return typeName
}

func isDorisTemporalType(typeName string) bool {
	return typeName == "date" || typeName == "datetime" || strings.HasPrefix(typeName, "timestamp")
}

func dorisColumnDefinition(columnsSQL, field string) (string, bool) {
	parts := strings.Fields(strings.Trim(strings.TrimSpace(field), "`"))
	if len(parts) != 1 {
		return "", false
	}
	fieldKey := normalizedColumnKey(parts[0])
	for _, line := range strings.Split(columnsSQL, "\n") {
		parts := strings.Fields(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ",")))
		if len(parts) < 2 || normalizedColumnKey(strings.Trim(parts[0], "`")) != fieldKey {
			continue
		}
		return strings.Trim(strings.TrimSpace(strings.Join(parts[1:], " ")), "`"), true
	}
	return "", false
}

func (s *JobService) validateDorisSyncJob(job domain.SyncJob) error {
	if !isDorisSyncJob(job) {
		return nil
	}
	if job.SyncMode != domain.SyncModeOverwrite && job.SyncMode != domain.SyncModeIncremental {
		return errors.New("Doris 同步任务仅支持全量覆盖或字段增量")
	}
	// A managed Stream Load connector has only one event time in its JSON
	// records. The platform uses this field to choose the source window.
	if job.SQLMode != domain.SQLModeCustom {
		if err := validateDorisIncrementalSourceColumn(job); err != nil && job.SyncMode == domain.SyncModeIncremental && len(job.DorisSink.Endpoints) == 0 {
			return err
		}
	}
	if job.DorisSink.ScheduleHours != 0 && job.DorisSink.ScheduleHours != 12 && job.DorisSink.ScheduleHours != 24 {
		return fmt.Errorf("Doris 同步间隔仅支持 12 或 24 小时")
	}
	if job.DorisSink.LookbackHours < 0 || job.DorisSink.LookbackHours > 720 {
		return errors.New("Doris 增量回溯小时数必须在 0 到 720 之间")
	}
	if job.DorisSink.CompletionMarginMinutes < 0 || job.DorisSink.CompletionMarginMinutes > 720 {
		return fmt.Errorf("Doris 上次任务完成等待时间必须在 0 到 720 分钟之间")
	}
	if job.SyncMode == domain.SyncModeIncremental && dorisCompletionMarginMinutes(job) >= normalizedDorisScheduleHours(job)*60 {
		return fmt.Errorf("Doris 上次任务完成等待时间必须小于同步间隔")
	}
	if err := validateDorisSyncConfig(job); err != nil {
		return err
	}
	for index, endpoint := range dorisSyncEndpoints(job) {
		columns, err := s.loadDorisEndpointColumns(endpoint)
		if err != nil {
			return fmt.Errorf("读取 Doris 第 %d 端（%s.%s）表结构失败: %w", index+1, endpoint.SourceDatabase, endpoint.SourceTable, err)
		}
		if err := validateDorisEndpointStructure(job.SyncMode, endpoint, columns); err != nil {
			return fmt.Errorf("Doris 第 %d 端（%s.%s）配置无效: %w", index+1, endpoint.SourceDatabase, endpoint.SourceTable, err)
		}
	}
	if strings.TrimSpace(job.DorisSink.FENodes) == "" || strings.TrimSpace(job.DorisSink.Username) == "" || strings.TrimSpace(job.DorisSink.SecretName) == "" {
		return errors.New("Doris 同步任务缺少 FE 地址、用户名或连接 Secret")
	}
	if !isLakehouseEndpoint(job.SourceID) {
		return errors.New("Doris 同步任务的同步源必须是湖仓表")
	}
	return nil
}

func (s *JobService) loadDorisEndpointColumns(endpoint domain.DorisSyncEndpoint) ([]domain.SourceColumn, error) {
	client, err := newIcebergRESTCatalogClient(s.templates.cfg)
	if err != nil {
		return nil, err
	}
	structure, err := client.LoadTableStructure(endpoint.SourceDatabase, endpoint.SourceTable)
	if err != nil {
		return nil, err
	}
	return structure.Columns, nil
}

func validateDorisEndpointStructure(syncMode domain.SyncMode, endpoint domain.DorisSyncEndpoint, columns []domain.SourceColumn) error {
	cursor := strings.TrimSpace(endpoint.IncrementalField)
	mappedColumns := make(map[string]domain.SourceColumn, len(columns))
	for _, column := range columns {
		mappedColumns[normalizedColumnKey(column.Name)] = column
	}
	for _, name := range dorisColumnNames(endpoint.ColumnsSQL) {
		if _, ok := mappedColumns[normalizedColumnKey(name)]; !ok {
			return fmt.Errorf("Doris 字段 %q 不存在于源表，无法按目标列顺序生成同步语句", name)
		}
	}
	if syncMode != domain.SyncModeIncremental {
		return nil
	}
	column, ok := mappedColumns[normalizedColumnKey(cursor)]
	if !ok {
		return fmt.Errorf("增量字段 %q 不存在于源表", cursor)
	}
	if column.Nullable {
		return fmt.Errorf("增量字段 %q 不能为 nullable", cursor)
	}
	typeName := normalizeAccelerationIcebergType(column.DataType)
	if !isDorisTemporalType(typeName) && typeName != "time" && !strings.HasPrefix(typeName, "time(") {
		return fmt.Errorf("Doris 周期增量字段 %q 的类型 %s 不支持时间窗口，不得使用数值或字符串字段", cursor, column.DataType)
	}
	return nil
}

func normalizeDorisSinkDefaults(jobType domain.JobType, sink domain.DorisSinkConfig) domain.DorisSinkConfig {
	if jobType != domain.JobTypeDorisSync {
		return sink
	}
	if sink.LookbackHours == 0 {
		sink.LookbackHours = defaultDorisIncrementalLookbackHours
	}
	if sink.ScheduleHours == 0 {
		sink.ScheduleHours = 12
	}
	if sink.CompletionMarginMinutes == 0 {
		sink.CompletionMarginMinutes = defaultDorisCompletionMarginMinutes
	}
	return sink
}

func dorisScheduleCron(hours int) string {
	if hours == 24 {
		return "0 0 0 * * *"
	}
	return "0 0 0,12 * * *"
}

func normalizedDorisScheduleHours(job domain.SyncJob) int {
	if job.DorisSink.ScheduleHours == 12 || job.DorisSink.ScheduleHours == 24 {
		return job.DorisSink.ScheduleHours
	}
	if parts := strings.Fields(strings.TrimSpace(job.Schedule.Cron)); len(parts) == 5 && parts[2] == "*" && parts[3] == "*" && parts[4] == "*" {
		if hours := strings.Split(parts[1], ","); len(hours) == 1 && strings.TrimSpace(hours[0]) == "0" {
			return 24
		}
	}
	return 12
}

func dorisCompletionMarginMinutes(job domain.SyncJob) int {
	if job.DorisSink.CompletionMarginMinutes > 0 {
		return job.DorisSink.CompletionMarginMinutes
	}
	return defaultDorisCompletionMarginMinutes
}

func validateDorisColumnDefinitions(columnsSQL string) error {
	columns := dorisColumnNames(columnsSQL)
	if len(columns) == 0 {
		return errors.New("Doris 同步任务请填写有效的 Stream Load 字段")
	}
	seen := make(map[string]struct{}, len(columns))
	for _, name := range columns {
		key := normalizedColumnKey(name)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("Doris 目标字段 %q 重复", name)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateDorisIncrementalColumnsSQL(field, columnsSQL string) error {
	if err := validateDorisColumnDefinitions(columnsSQL); err != nil {
		return err
	}
	fieldType := ""
	fieldKey := normalizedColumnKey(field)
	for _, line := range strings.Split(columnsSQL, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ","))
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		name := strings.Trim(parts[0], "`")
		if normalizedColumnKey(name) == fieldKey {
			fieldType = strings.ToLower(strings.TrimSpace(strings.Join(parts[1:], " ")))
		}
	}
	if fieldType == "" {
		return fmt.Errorf("Doris 增量字段 %q 必须出现在目标字段定义中", field)
	}
	icebergType := mapDorisTypeToIceberg(fieldType)
	if icebergType == "" || !accelerationCursorTypeSupported(icebergType) {
		return fmt.Errorf("Doris 增量字段 %q 的类型 %s 不支持过滤", field, fieldType)
	}
	return nil
}

// mapDorisTypeToIceberg limits the SQL predicate to Doris types that preserve
// an ordered cursor when the selected column is loaded. VARCHAR is intentionally
// excluded because mixed-width timestamps would compare lexicographically.
func mapDorisTypeToIceberg(dorisType string) string {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(dorisType), " ", ""))
	switch {
	case normalized == "boolean":
		return ""
	case normalized == "tinyint" || normalized == "smallint" || normalized == "int" || normalized == "integer":
		return "int"
	case normalized == "bigint" || normalized == "largeint":
		return "long"
	case strings.HasPrefix(normalized, "decimal("):
		return normalized
	case normalized == "date" || normalized == "datev2":
		return "date"
	case strings.HasPrefix(normalized, "datetime"):
		return strings.Replace(normalized, "datetime", "timestamp", 1)
	case strings.HasPrefix(normalized, "timestamp"):
		return normalized
	case normalized == "string" || strings.HasPrefix(normalized, "varchar") || strings.HasPrefix(normalized, "char") || normalized == "text" || strings.HasPrefix(normalized, "float") || strings.HasPrefix(normalized, "double"):
		return ""
	default:
		return ""
	}
}

func validDorisColumnIdentifier(value string) bool {
	for _, r := range value {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return value != ""
}

type dorisLoadProperties map[string]string

func (p dorisLoadProperties) get(key, fallback string) string {
	if value := strings.TrimSpace(p[key]); value != "" {
		return value
	}
	return fallback
}

func (s *ArtifactTemplateService) buildManagedDorisSinkSQL(job domain.SyncJob, sql string, snapshotID string) (string, error) {
	loadProps := make(dorisLoadProperties)
	for _, item := range strings.Split(s.cfg.DorisStreamLoadProps, ",") {
		key, value, ok := strings.Cut(item, "=")
		if ok && strings.TrimSpace(key) != "" {
			loadProps[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	if strings.TrimSpace(job.DorisSink.ColumnsSQL) == "" {
		return "", errors.New("Doris 同步任务请填写 Stream Load 字段顺序")
	}
	options := []string{
		"  'connector' = 'doris'",
		"  'fenodes' = '${DORIS_FE_NODES}'",
		"  'table.identifier' = '${DORIS_DATABASE}.${DORIS_TABLE}'",
		"  'username' = '${DORIS_USERNAME}'",
		"  'password' = '${DORIS_PASSWORD}'",
		"  'sink.label-prefix' = '${DORIS_LABEL_PREFIX}'",
		"  'sink.enable-2pc' = 'false'",
		"  'sink.enable-delete' = 'false'",
		"  'sink.buffer-flush.max-rows' = '10000'",
		"  'sink.buffer-flush.interval' = '10s'",
		// The managed runner executes one window and exits. A streaming sink
		// never reaches FINISHED, so use batch and flush the final buffer.
		fmt.Sprintf(`  'sink.properties.columns' = '%s'`, escapeSQLString(strings.Join(dorisColumnNames(job.DorisSink.ColumnsSQL), ", "))),
	}
	for _, option := range []string{
		fmt.Sprintf(`  'sink.properties.format' = '%s'`, escapeSQLString(loadProps.get("format", "json"))),
		fmt.Sprintf(`  'sink.properties.read_json_by_line' = '%s'`, escapeSQLString(loadProps.get("read_json_by_line", "true"))),
		fmt.Sprintf(`  'sink.properties.strict_mode' = '%s'`, escapeSQLString(loadProps.get("strict_mode", "true"))),
		fmt.Sprintf(`  'sink.properties.partial_columns' = '%s'`, escapeSQLString(loadProps.get("partial_columns", "true"))),
	} {
		options = append(options, option)
	}
	sink := fmt.Sprintf(`CREATE TABLE doris_stage_sink (
%s
) WITH (
%s
);`, strings.Join(dorisSourceColumnDefs(job.DorisSink.ColumnsSQL), ",\n"), strings.Join(options, ",\n"))
	// The stage table is declared in Doris target column order. Project the
	// same order for both full and incremental loads so a source table with a
	// different physical column order cannot shift values between columns.
	names := dorisColumnNames(job.DorisSink.ColumnsSQL)
	columns := "`" + strings.Join(names, "`, `") + "`"
	sql = dorisSourceSnapshotSQL(sql, job, snapshotID)
	insert := projectManagedDorisInsert(rewriteDorisInsertTarget(sql), quoteLakehousePath(job.SourceCatalog, job.SourceDatabase, job.SourceTable), columns)
	return wrapManagedBootstrapSQL([]string{
		s.buildManagedCatalogBootstrapSQLForCatalog(job.SourceCatalog),
		sink,
		fmt.Sprintf("USE CATALOG %s;\nUSE %s;", job.SourceCatalog, job.SourceDatabase),
	}) + "\n\n" + insert, nil
}

// buildMultiEndpointDorisSQL uses one positional staging schema for all
// endpoints. Each INSERT fills only that endpoint's parsed source columns.
// Sending each endpoint's own staging schema would make the runner replace
// only the first INSERT and lose later, differently shaped inserts.
func (s *ArtifactTemplateService) buildMultiEndpointDorisSQL(job domain.SyncJob, snapshotID string) string {
	endpoints := dorisSyncEndpoints(job)
	if len(endpoints) == 0 {
		return ""
	}
	allColumns := make([]string, 0)
	seen := make(map[string]struct{})
	for _, endpoint := range endpoints {
		for _, name := range dorisColumnNames(endpoint.ColumnsSQL) {
			key := normalizedColumnKey(name)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			allColumns = append(allColumns, name)
		}
	}
	loadProps := make(dorisLoadProperties)
	for _, item := range strings.Split(s.cfg.DorisStreamLoadProps, ",") {
		key, value, ok := strings.Cut(item, "=")
		if ok && strings.TrimSpace(key) != "" {
			loadProps[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	inserts := make([]string, 0, len(endpoints))
	for _, endpoint := range endpoints {
		sourcePath := quoteLakehousePath(endpoint.SourceCatalog, endpoint.SourceDatabase, endpoint.SourceTable)
		if snapshotID != "" {
			sourcePath += " FOR SYSTEM_TIME AS OF " + snapshotID
		}
		names := make([]string, 0, len(dorisColumnNames(endpoint.ColumnsSQL)))
		for _, name := range dorisColumnNames(endpoint.ColumnsSQL) {
			names = append(names, escapeDorisIdentifier(name))
		}
		columns := "`" + strings.Join(names, "`, `") + "`"
		statement := fmt.Sprintf("INSERT INTO doris_stage_sink\nSELECT %s\nFROM %s", columns, sourcePath)
		if job.SyncMode == domain.SyncModeIncremental {
			field := quoteColumn(endpoint.IncrementalField)
			statement += fmt.Sprintf("\nWHERE %s >= TIMESTAMP '${WINDOW_START}'\n  AND %s < TIMESTAMP '${WINDOW_END}'", field, field)
		}
		inserts = append(inserts, statement+";")
	}
	stagingColumns := make([]string, 0, len(allColumns))
	for _, name := range allColumns {
		stagingColumns = append(stagingColumns, fmt.Sprintf("  `%s` string", escapeDorisIdentifier(name)))
	}
	options := []string{
		"  'connector' = 'doris'",
		"  'fenodes' = '${DORIS_FE_NODES}'",
		"  'table.identifier' = '${DORIS_DATABASE}.${DORIS_TABLE}'",
		"  'username' = '${DORIS_USERNAME}'",
		"  'password' = '${DORIS_PASSWORD}'",
		"  'sink.label-prefix' = '${DORIS_LABEL_PREFIX}'",
		"  'sink.enable-2pc' = 'false'",
		"  'sink.enable-delete' = 'false'",
		"  'sink.buffer-flush.max-rows' = '10000'",
		"  'sink.buffer-flush.interval' = '10s'",
		fmt.Sprintf(`  'sink.properties.columns' = '%s'`, escapeSQLString(strings.Join(allColumns, ", "))),
		fmt.Sprintf(`  'sink.properties.format' = '%s'`, escapeSQLString(loadProps.get("format", "json"))),
		fmt.Sprintf(`  'sink.properties.read_json_by_line' = '%s'`, escapeSQLString(loadProps.get("read_json_by_line", "true"))),
		fmt.Sprintf(`  'sink.properties.strict_mode' = '%s'`, escapeSQLString(loadProps.get("strict_mode", "true"))),
		fmt.Sprintf(`  'sink.properties.partial_columns' = '%s'`, escapeSQLString(loadProps.get("partial_columns", "true"))),
	}
	staging := fmt.Sprintf("CREATE TABLE doris_stage_sink (\n%s\n) WITH (\n%s\n);", strings.Join(stagingColumns, ",\n"), strings.Join(options, ",\n"))
	context := fmt.Sprintf("USE CATALOG %s;\nUSE %s;", quoteColumn(valueOrDefault(strings.TrimSpace(job.SourceCatalog), lakehouseFlinkCatalogName)), valueOrDefault(strings.TrimSpace(job.SourceDatabase), endpoints[0].SourceDatabase))
	return wrapManagedBootstrapSQL([]string{
		s.buildManagedCatalogBootstrapSQLForCatalog(valueOrDefault(job.SourceCatalog, lakehouseFlinkCatalogName)),
		staging,
		context,
	}) + "\n\n" + strings.Join(inserts, "\n")
}

func dorisSourceColumnDefs(columnsSQL string) []string {
	defs := make([]string, 0)
	for _, name := range dorisColumnNames(columnsSQL) {
		defs = append(defs, fmt.Sprintf("  `%s` string", name))
	}
	return defs
}

func dorisColumnNames(columnsSQL string) []string {
	names := make([]string, 0)
	for _, line := range strings.Split(columnsSQL, "\n") {
		parts := strings.Fields(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ",")))
		if len(parts) > 0 {
			name := strings.Trim(parts[0], "`")
			if validDorisColumnIdentifier(name) {
				names = append(names, name)
			}
		}
	}
	return names
}

func defaultDorisFENodes(source domain.SourceInstance) string {
	return net.JoinHostPort(dorisFEHost(source.Host), strconv.Itoa(dorisStreamLoadHTTPPort(source)))
}

func dorisStreamLoadHTTPPort(source domain.SourceInstance) int {
	if source.StreamLoadHTTPPort > 0 && source.StreamLoadHTTPPort <= 65535 {
		return source.StreamLoadHTTPPort
	}
	if source.Port > 0 && source.Port <= 65535 && source.Port != 9030 {
		return source.Port
	}
	return 8030
}

// setDorisCronTimeout leaves room for the previous run plus the configured
// completion wait. The generic 180-second deadline terminates this CronJob
// before it can restart the next window and is too short for full loads.
func setDorisCronTimeout(cronJob string, seconds int) string {
	const marker = "      activeDeadlineSeconds: 180\n"
	return strings.Replace(cronJob, marker, fmt.Sprintf("      activeDeadlineSeconds: %d\n", seconds), 1)
}

func buildDorisSecretName(jobID string) string {
	return "doris-" + k8sJoinedName(jobID, "credentials", 52)
}

func normalizeDorisSinkInput(sink domain.DorisSinkConfig, targetHTTPPort int) domain.DorisSinkConfig {
	sink.ColumnsSQL = strings.TrimSpace(sink.ColumnsSQL)
	sink.FENodes = strings.TrimSpace(sink.FENodes)
	sink.Username = strings.TrimSpace(sink.Username)
	sink.SecretName = strings.TrimSpace(sink.SecretName)
	sink.IncrementalField = strings.TrimSpace(sink.IncrementalField)
	if targetHTTPPort >= 1 && targetHTTPPort <= 65535 {
		sink.FENodes = dorisFEHost(sink.FENodes) + ":" + strconv.Itoa(targetHTTPPort)
	}
	return sink
}

// dorisFEHost accepts the host field users commonly enter into a source form,
// even if it already contains a scheme or a SQL port. FE nodes must have one
// host and one Stream Load HTTP port.
func dorisFEHost(value string) string {
	value = strings.TrimSpace(value)
	if strings.Contains(value, "://") {
		if parsed, err := url.Parse(value); err == nil && parsed.Hostname() != "" {
			value = parsed.Hostname()
		}
	}
	value = strings.Trim(value, "[]")
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = strings.Trim(host, "[]")
	}
	if strings.Count(value, ":") == 1 {
		if host, port, found := strings.Cut(value, ":"); found && port != "" && strings.Trim(port, "0123456789") == "" {
			value = host
		}
	}
	return strings.TrimSpace(value)
}

func dorisPreviousRunWaits(job domain.SyncJob) (leftWaitSeconds, finishWaitSeconds int) {
	left := time.Duration(normalizedDorisScheduleHours(job)) * time.Hour
	parts := strings.Fields(job.Schedule.Cron)
	if job.Schedule.Enabled && len(parts) == 5 && parts[2] == "*" && parts[3] == "*" && parts[4] == "*" {
		hours := strings.Split(parts[1], ",")
		minutes := strings.Split(parts[0], ",")
		if len(hours) > 1 && len(minutes) == 1 {
			interval := time.Duration(24/len(hours)) * time.Hour
			if interval > 0 && 24%len(hours) == 0 {
				left = interval
			}
		}
	}
	return maxInt(int(left.Seconds())-(60*60), 60), dorisCompletionMarginMinutes(job) * 60
}

func (s *ArtifactTemplateService) buildDorisCronJob(job domain.SyncJob) string {
	cronJob := s.buildGeneratedCronJob(job)
	leftWait, finishWait := dorisPreviousRunWaits(job)
	completion := fmt.Sprintf(`
                  started=$(date +%%s)
                  window_complete=0
                  window_failed=0
                  latest_finished_ts=0
                  max_restart_ts=0
                  while true; do
                    deployment=$(kubectl get flinkdeployment %s -n %s -o json 2>/dev/null || true)
                    status=$(printf '%%s' "$deployment" | grep -o '"state":"[^"]*"' | head -n 1 | cut -d: -f2 | tr -d '"')
                    created_ts=$(printf '%%s' "$deployment" | grep -o '"creationTimestamp":"[^"]*"' | head -n 1 | cut -d: -f2- | tr -d '"')
                    finished_at=$(printf '%%s' "$deployment" | grep -o '"finishedAt":"[^"]*"' | head -n 1 | cut -d: -f2- | tr -d '"')
                    restarted_at=$(printf '%%s' "$deployment" | grep -o 'lakehouse-platform/scheduled-at=[^" ]*' | head -n 1 | cut -d= -f2)
                    live_ts=$(date -D '%%s' -d "${created_ts:-now}" +%%s 2>/dev/null || echo 0)
                    finished_ts=$(date -D '%%s' -d "${finished_at:-now}" +%%s 2>/dev/null || echo 0)
                    restarted_ts=$(date -D '%%s' -d "${restarted_at:-now}" +%%s 2>/dev/null || echo 0)
                    if [ -n "$deployment" ]; then
                      if [ "$finished_ts" -gt "$latest_finished_ts" ]; then
                        latest_finished_ts=$finished_ts
                      fi
                      if [ "$restarted_ts" -gt "$max_restart_ts" ]; then
                        max_restart_ts=$restarted_ts
                      fi
                    fi
                    case "$status" in
                      FINISHED) window_complete=1 ;;
                      FAILED|CANCELED|FAILING) window_failed=1 ;;
                    esac
                    case "$status" in
                      FINISHED|FAILED|CANCELED|FAILING|SUSPENDED) ready=1 ;;
                      *) ready=0 ;;
                    esac
                    if [ "$window_failed" = 1 ]; then
                      echo "[$(date)] The previous Doris window failed; skipping this restart." >&2
                      exit 1
                    fi
                    if [ "$window_complete" = 1 ] && [ "$ready" = 1 ]; then
                      break
                    fi
                    if [ $(( $(date +%%s) - started )) -ge %d ]; then
                      echo "[$(date)] The previous Doris window did not finish and become ready within %d minutes; skipping this restart." >&2
                      exit 1
                    fi
                    sleep 30
                  done
                  sleep %d
                  # A finished state can belong to an earlier load. Only start
                  # when the current release has completed; first deployment
                  # may start as soon as the operator has made it ready.
                  ready_ts=$(date -D '%%s' -d "${finished_at:-$created_ts}" +%%s 2>/dev/null || echo 0)
                  if [ "$latest_finished_ts" -le "$max_restart_ts" ] && [ "$ready_ts" -le "$max_restart_ts" ]; then
                    echo "[$(date)] The previous Doris deployment has not completed its configured window; skipping this restart." >&2
                    exit 1
                  fi
                  echo "[$(date)] Previous Doris window finished; waiting %d minutes to let metadata settle."`, s.ResourceRefs(job).FlinkDeploymentName, s.cfg.KubernetesNamespace, leftWait, leftWait/60, finishWait, finishWait/60)
	cronJob = strings.Replace(cronJob, `                  RESTART_NONCE="$(date +%s)"`, completion+"\n"+`                  RESTART_NONCE="$(date +%s)"`, 1)
	cronJob = setDorisCronTimeout(cronJob, leftWait+finishWait+300)
	scheduledMarker := "RESTART_NONCE=\"$(date +%s)\""
	if !strings.Contains(cronJob, scheduledMarker) {
		return cronJob
	}
	cronJob = strings.Replace(cronJob, scheduledMarker, "SCHEDULED_AT=\"$(date -u '+%Y-%m-%dT%H:%M:%SZ')\"\n"+`                  RESTART_NONCE="$(date +%s)"`, 1)
	patchMarker := "                  kubectl patch flinkdeployment"
	if !strings.Contains(cronJob, patchMarker) {
		return cronJob
	}
	annotation := fmt.Sprintf(`                  kubectl annotate flinkdeployment %s -n %s lakehouse-platform/scheduled-at="${SCHEDULED_AT}" --overwrite`+"\n", s.ResourceRefs(job).FlinkDeploymentName, s.cfg.KubernetesNamespace)
	return strings.Replace(cronJob, patchMarker, annotation+patchMarker, 1)
}

func buildDorisSecretYAML(job domain.SyncJob, namespace string) string {
	secretName := strings.TrimSpace(job.DorisSink.SecretName)
	if secretName == "" {
		secretName = buildDorisSecretName(job.ID)
	}
	return fmt.Sprintf(`apiVersion: v1
kind: Secret
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/part-of: lakehouse-platform
type: Opaque
data:
  password: %s
`, secretName, namespace, base64.StdEncoding.EncodeToString([]byte(job.DorisSink.Password)))
}

func secretDigest(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func (s *JobService) prepareDorisJobForArtifact(auth AuthContext, job domain.SyncJob) (domain.SyncJob, error) {
	target, err := s.store.GetUsableSource(job.TenantID, job.TargetSourceID)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if target.Type != domain.SourceTypeDoris {
		return domain.SyncJob{}, errors.New("Doris 同步任务的同步目标必须是 Doris 数据源")
	}
	if target.StreamLoadHTTPPort <= 0 && (target.Port <= 0 || target.Port > 65535) {
		return domain.SyncJob{}, errors.New("Doris 数据源请配置有效的 Stream Load HTTP 端口")
	}
	// The source's FE HTTP address is authoritative. A stored hostname can
	// change from a single node to a load balancer, and a URL/path is not a
	// valid connector fenodes value.
	job.DorisSink.FENodes = defaultDorisFENodes(target)
	if job.SyncMode == domain.SyncModeIncremental {
		job.DorisSink.LookbackHours = dorisLookbackHours(job)
		job.DorisSink.ScheduleHours = normalizedDorisScheduleHours(job)
		job.DorisSink.CompletionMarginMinutes = dorisCompletionMarginMinutes(job)
	}
	if strings.TrimSpace(job.DorisSink.Username) == "" {
		job.DorisSink.Username = target.Username
	}
	if strings.TrimSpace(job.DorisSink.SecretName) == "" {
		job.DorisSink.SecretName = buildDorisSecretName(job.ID)
	}
	if job.DorisSink.Password == "" || job.DorisSink.SourcePasswordDigest != secretDigest(target.Password) {
		job.DorisSink.Password = target.Password
		job.DorisSink.SourcePasswordDigest = secretDigest(target.Password)
	}
	if job.SyncMode == domain.SyncModeIncremental {
		job.Schedule = domain.ScheduleSpec{Enabled: true, Cron: dorisScheduleCron(normalizedDorisScheduleHours(job))}
	}
	return s.persistPreparedDorisJob(job)
}

func (s *JobService) prepareDorisJobForRelease(auth AuthContext, job domain.SyncJob) (domain.SyncJob, error) {
	job, err := s.prepareDorisJobForArtifact(auth, job)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if job.SyncMode == domain.SyncModeIncremental {
		job.Schedule = domain.ScheduleSpec{Enabled: true, Cron: dorisScheduleCron(normalizedDorisScheduleHours(job))}
	}
	return s.persistPreparedDorisJob(job)
}

func (s *JobService) createDorisRelease(auth AuthContext, job domain.SyncJob, applySync bool) (domain.JobRelease, error) {
	job, err := s.prepareDorisJobForArtifact(auth, job)
	if err != nil {
		return domain.JobRelease{}, err
	}
	preview, err := s.templates.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		return domain.JobRelease{}, err
	}
	preview.SecretYAML = buildDorisSecretYAML(job, s.templates.cfg.KubernetesNamespace)
	if err := s.templates.ValidateRuntimeArtifactNames(job, preview.FlinkDeploymentYAML, preview.CronJobYAML); err != nil {
		return domain.JobRelease{}, err
	}
	configMapYAML := s.templates.BuildConfigMapYAML(job, preview)
	version, err := s.store.NextReleaseVersion(job.ID)
	if err != nil {
		return domain.JobRelease{}, err
	}
	release := domain.JobRelease{
		ID:                  store.NewID("rel"),
		JobID:               job.ID,
		TenantID:            job.TenantID,
		ResourceScope:       job.ResourceScope,
		CreatedBy:           auth.User.ID,
		Version:             version,
		SQL:                 preview.SQL,
		FlinkDeploymentYAML: preview.FlinkDeploymentYAML,
		CronJobYAML:         preview.CronJobYAML,
		SecretYAML:          preview.SecretYAML,
		CreatedAt:           time.Now(),
	}
	job.Status = domain.JobStatusPublished
	job.UpdatedAt = time.Now()
	savedRelease, err := s.store.RecordRelease(job, release)
	if err != nil {
		return domain.JobRelease{}, err
	}
	rebuildLineageBestEffort(s.lineage, auth, job, savedRelease.SQL)
	if s.runs != nil {
		if err := s.runs.RecordManualRelease(job, savedRelease.ID); err != nil {
			return domain.JobRelease{}, err
		}
	}
	if applySync {
		if err := s.applyRuntime(job, savedRelease.ID, configMapYAML, preview); err != nil {
			return domain.JobRelease{}, err
		}
	} else {
		s.applyRuntimeAsync(job, savedRelease.ID, configMapYAML, preview)
	}
	return savedRelease, nil
}

func (s *JobService) persistPreparedDorisJob(job domain.SyncJob) (domain.SyncJob, error) {
	if err := s.validateDorisSyncJob(job); err != nil {
		return domain.SyncJob{}, err
	}
	job.UpdatedAt = time.Now()
	if err := s.store.UpdateJob(job); err != nil {
		return domain.SyncJob{}, err
	}
	return job, nil
}

func rewriteDorisInsertTarget(sql string) string {
	lines := strings.Split(sql, "\n")
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(strings.ToUpper(trimmed), "INSERT INTO ") {
			continue
		}
		targetStart := strings.Index(line, trimmed) + len("INSERT INTO ")
		for targetStart < len(line) && (line[targetStart] == ' ' || line[targetStart] == '\t') {
			targetStart++
		}
		targetEnd := targetStart
		for targetEnd < len(line) && line[targetEnd] != ' ' && line[targetEnd] != '\t' {
			targetEnd++
		}
		lines[index] = line[:targetStart] + "doris_stage_sink" + line[targetEnd:]
		return strings.Join(lines, "\n")
	}
	return sql
}

func nextDorisTargetToken(value string) string {
	value = strings.TrimLeft(value, " \t\r\n")
	end := 0
	for end < len(value) && !strings.ContainsRune(" \t\r\n", rune(value[end])) {
		end++
	}
	return value[:end]
}

func preserveDorisSinkCredentials(next, current domain.DorisSinkConfig) domain.DorisSinkConfig {
	if next.Password == "" {
		next.Password = current.Password
	}
	if next.SourcePasswordDigest == "" {
		next.SourcePasswordDigest = current.SourcePasswordDigest
	}
	return next
}

func normalizeDorisReplicaLine(input string, replicas int) string {
	lines := strings.SplitAfter(input, "\n")
	for index, line := range lines {
		if strings.TrimSpace(line) == "taskManager:" && index+1 < len(lines) {
			next := strings.TrimSpace(lines[index+1])
			if strings.HasPrefix(next, "replicas:") {
				content, newline := splitFlinkYAMLLine(lines[index+1])
				lines[index+1] = content[:strings.Index(content, ":")+1] + " " + strconv.Itoa(maxInt(replicas, 1)) + newline
				break
			}
		}
	}
	return strings.Join(lines, "")
}

func (s *ArtifactTemplateService) buildDorisFlinkDeploymentFromTemplate(job domain.SyncJob, template string, resourceSpecs ...domain.ResourceSpec) string {
	resourceSpec := job.Resources
	if len(resourceSpecs) > 0 {
		resourceSpec = resourceSpecs[0]
	}
	resources := s.ResourceRefs(job)
	runtimeResources := normalizeFlinkRuntimeResources(resourceSpec)
	defaultDeployment := renderFlinkDeploymentTemplate(defaultFlinkDeploymentTemplate(), runtimeResources,
		resources.FlinkDeploymentName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		s.cfg.KubernetesFlinkImage,
		s.cfg.KubernetesFlinkSA,
		runtimeResources.TaskManagerReplicas,
		s.flinkHAStorageDir(job),
		s.flinkCheckpointDir(job),
		s.flinkSavepointDir(job),
		s.checkpointInterval(job),
		s.cfg.S3Endpoint,
		s.cfg.S3PathStyleAccess,
		s.cfg.S3AccessKey,
		s.cfg.S3SecretKey,
		s.resourceLabelsYAML(job, 8),
		resources.ConfigMapName,
		s.cfg.FlinkJarsPVC,
		s.cfg.FetchDepsImage,
		s.cfg.FetchDepsImage,
		s.cfg.FlinkRunnerJarURL,
		s.cfg.IcebergRuntimeJarURL,
		s.cfg.IcebergAWSBundleJarURL,
		s.cfg.MySQLDriverJarURL,
		s.cfg.ClickHouseDriverJarURL,
		s.cfg.ClickHouseFlinkJarURL,
		s.cfg.HadoopClientAPIJarURL,
		s.cfg.HadoopClientRuntimeJarURL,
		s.cfg.S3PrestoPluginJarURL,
		s.cfg.FlinkParquetJarURL,
		s.cfg.FlinkJDBCConnectorJarURL,
		s.cfg.HTTPCore5JarURL,
		s.cfg.HTTPClient5JarURL,
		s.cfg.HTTPCore5H2JarURL,
		runtimeResources.Parallelism,
	)
	deployment := renderFlinkDeploymentTemplate(template, runtimeResources,
		resources.FlinkDeploymentName,
		s.cfg.KubernetesNamespace,
		s.resourceLabelsYAML(job, 4),
		s.cfg.KubernetesFlinkImage,
		s.cfg.KubernetesFlinkSA,
		runtimeResources.TaskManagerReplicas,
		s.flinkHAStorageDir(job),
		s.flinkCheckpointDir(job),
		s.flinkSavepointDir(job),
		s.checkpointInterval(job),
		s.cfg.S3Endpoint,
		s.cfg.S3PathStyleAccess,
		s.cfg.S3AccessKey,
		s.cfg.S3SecretKey,
		s.resourceLabelsYAML(job, 8),
		resources.ConfigMapName,
		s.cfg.FlinkJarsPVC,
		s.cfg.FetchDepsImage,
		s.cfg.FetchDepsImage,
		s.cfg.FlinkRunnerJarURL,
		s.cfg.IcebergRuntimeJarURL,
		s.cfg.IcebergAWSBundleJarURL,
		s.cfg.MySQLDriverJarURL,
		s.cfg.ClickHouseDriverJarURL,
		s.cfg.ClickHouseFlinkJarURL,
		s.cfg.HadoopClientAPIJarURL,
		s.cfg.HadoopClientRuntimeJarURL,
		s.cfg.S3PrestoPluginJarURL,
		s.cfg.FlinkParquetJarURL,
		s.cfg.FlinkJDBCConnectorJarURL,
		s.cfg.HTTPCore5JarURL,
		s.cfg.HTTPClient5JarURL,
		s.cfg.HTTPCore5H2JarURL,
		runtimeResources.Parallelism,
	)
	deployment = setDorisRuntimeModeBatch(deployment)
	if strings.Contains(deployment, "%!") {
		// Templates saved before the Doris runtime existed still carry the
		// default argument order but may contain the SQL runner's literal
		// percent sign. Missing fixed roles start from the rendered default.
		unrendered := deployment
		repaired, err := repairDorisLegacyRuntimeTemplate(unrendered, defaultDeployment)
		if err != nil {
			deployment = defaultDeployment
		} else {
			deployment = repaired
		}
	}
	if job.SyncMode == domain.SyncModeIncremental {
		deployment = setDorisIncrementalWindow(deployment, dorisLookbackHours(job))
		deployment = setDorisRestartStrategyNone(deployment)
	}
	volumeNames := dorisVolumeNamesFor(resources.BaseName)
	for _, replacement := range [][2]string{
		{"- name: " + dorisSQLTemplateVolume, "- name: " + volumeNames.sqlTemplate},
		{"- name: " + dorisRenderedSQLVolume, "- name: " + volumeNames.renderedSQL},
		{" /" + dorisSQLTemplateVolume + "/", " /" + volumeNames.sqlTemplate + "/"},
		{" /" + dorisRenderedSQLVolume + "/", " /" + volumeNames.renderedSQL + "/"},
	} {
		deployment = strings.ReplaceAll(deployment, replacement[0], replacement[1])
	}
	return deployment
}
