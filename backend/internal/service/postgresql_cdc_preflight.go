package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

// validatePostgreSQLCDCRelease runs the real source-side checks before a
// PostgreSQL CDC release. It never creates or alters publications or slots.
func (s *JobService) validatePostgreSQLCDCRelease(auth AuthContext, job domain.SyncJob) error {
	if !isPostgreSQLCDCJob(job) {
		return nil
	}
	capability := s.PostgreSQLCDCCapability(auth)
	if !capability.Enabled {
		return errors.New(capability.Reason)
	}
	source, err := s.store.GetUsableSource(auth.CurrentTenantID, job.SourceID)
	if err != nil {
		return err
	}
	if source.Type != domain.SourceTypePostgreSQL {
		return nil
	}
	databaseName := strings.TrimSpace(job.SourceDatabase)
	if databaseName == "" {
		databaseName = strings.TrimSpace(source.DatabaseName)
	}
	table, err := s.store.GetUsableTable(auth.CurrentTenantID, job.SourceID, job.SourceTableID)
	if err != nil {
		return postgreSQLCDCReleaseError("加载任务源表元数据失败：%v", err)
	}
	schemaName, tableName := splitPostgreSQLTableName(table.TableName)
	if strings.TrimSpace(job.SourceTable) != "" {
		jobSchema, jobTable := splitPostgreSQLTableName(job.SourceTable)
		if !strings.EqualFold(jobSchema, schemaName) || !strings.EqualFold(jobTable, tableName) {
			return postgreSQLCDCReleaseError("任务源表 %q 与平台保存的源表 %q 不一致；预检与 SQL 渲染必须使用同一张表，请重新探表并更新任务", job.SourceTable, table.TableName)
		}
	}
	if strings.TrimSpace(table.DatabaseName) != "" && !strings.EqualFold(strings.TrimSpace(table.DatabaseName), databaseName) {
		return postgreSQLCDCReleaseError("任务源库 %q 与源表元数据中的库 %q 不一致，请重新探表并更新任务", databaseName, table.DatabaseName)
	}
	priorIdentity, hasPriorRelease, err := s.postgreSQLCDCPriorReleaseIdentity(auth, job.ID)
	if err != nil {
		return postgreSQLCDCReleaseError("读取历史发布失败：%v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	probe := postgreSQLSourceProbe{source: source, defaultDatabaseName: source.DatabaseName}
	db, err := probe.open(databaseName)
	if err != nil {
		return postgreSQLCDCReleaseError("无法连接 PostgreSQL 源库：%v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return postgreSQLCDCReleaseError("无法连接 PostgreSQL 源库：%v", err)
	}

	if err := checkPostgreSQLLogicalReplication(ctx, db, job, source, table, schemaName, tableName, databaseName, priorIdentity, hasPriorRelease); err != nil {
		return err
	}
	return nil
}

func checkPostgreSQLLogicalReplication(
	ctx context.Context,
	db *sql.DB,
	job domain.SyncJob,
	source domain.SourceInstance,
	table domain.SourceTable,
	schemaName string,
	tableName string,
	databaseName string,
	priorIdentity postgreSQLCDCSourceIdentity,
	hasPriorRelease bool,
) error {
	var walLevel string
	if err := db.QueryRowContext(ctx, "SHOW wal_level").Scan(&walLevel); err != nil {
		return postgreSQLCDCReleaseError("读取 wal_level 失败：%v", err)
	}
	if !strings.EqualFold(strings.TrimSpace(walLevel), "logical") {
		return postgreSQLCDCReleaseError("wal_level 当前为 %q，必须为 logical；请由 DBA 修改 PostgreSQL 配置并重启后重试", strings.TrimSpace(walLevel))
	}

	var maxWALSenders, maxReplicationSlots int
	if err := scanPostgreSQLIntSetting(ctx, db, "max_wal_senders", &maxWALSenders); err != nil {
		return postgreSQLCDCReleaseError("读取 max_wal_senders 失败：%v", err)
	}
	if maxWALSenders < 1 {
		return postgreSQLCDCReleaseError("max_wal_senders=%d，必须至少为 1 才能进行逻辑复制", maxWALSenders)
	}
	if err := scanPostgreSQLIntSetting(ctx, db, "max_replication_slots", &maxReplicationSlots); err != nil {
		return postgreSQLCDCReleaseError("读取 max_replication_slots 失败：%v", err)
	}

	var isSuperuser, canReplicate bool
	if err := db.QueryRowContext(ctx, `
		SELECT rolsuper, rolreplication
		FROM pg_catalog.pg_roles
		WHERE rolname = current_user
	`).Scan(&isSuperuser, &canReplicate); err != nil {
		return postgreSQLCDCReleaseError("读取当前账号复制权限失败：%v", err)
	}
	if !isSuperuser && !canReplicate {
		return postgreSQLCDCReleaseError("当前账号 %q 没有 REPLICATION 权限，也不是 superuser；逻辑复制账号必须具备 REPLICATION", strings.TrimSpace(source.Username))
	}

	var schemaUsage, tableSelect, databaseConnect bool
	if err := db.QueryRowContext(ctx, "SELECT has_schema_privilege(current_user, $1, 'USAGE')", schemaName).Scan(&schemaUsage); err != nil {
		return postgreSQLCDCReleaseError("检查 schema 权限失败：%v", err)
	}
	if !schemaUsage {
		return postgreSQLCDCReleaseError("当前账号对 schema %q 没有 USAGE 权限", schemaName)
	}
	qualified := schemaName + "." + tableName
	if err := db.QueryRowContext(ctx, "SELECT has_table_privilege(current_user, $1, 'SELECT')", qualified).Scan(&tableSelect); err != nil {
		return postgreSQLCDCReleaseError("检查表权限失败：%v", err)
	}
	if !tableSelect {
		return postgreSQLCDCReleaseError("当前账号对表 %q 没有 SELECT 权限，无法完成快照或读取 publication", qualified)
	}
	if err := db.QueryRowContext(ctx, "SELECT has_database_privilege(current_user, current_database(), 'CONNECT')").Scan(&databaseConnect); err != nil {
		return postgreSQLCDCReleaseError("检查数据库连接权限失败：%v", err)
	}
	if !databaseConnect {
		return postgreSQLCDCReleaseError("当前账号对数据库 %q 没有 CONNECT 权限", databaseName)
	}

	primaryKeys, err := postgreSQLCDCPrimaryKeys(ctx, db, schemaName, tableName)
	if err != nil {
		return postgreSQLCDCReleaseError("读取主键失败：%v", err)
	}
	if len(primaryKeys) == 0 {
		return postgreSQLCDCReleaseError("表 %q 没有主键；Iceberg v2 upsert 和 REPLICA IDENTITY DEFAULT 都要求主键", qualified)
	}
	savedPrimaryKeys := primaryKeyColumns(table)
	if !samePostgreSQLColumnSequence(savedPrimaryKeys, primaryKeys) {
		return postgreSQLCDCReleaseError(
			"表 %q 的实际主键 (%s) 与平台保存的字段主键 (%s) 不一致；SQL 渲染使用的是保存的字段，请重新探表并更新任务后再发布",
			qualified, strings.Join(primaryKeys, ", "), strings.Join(savedPrimaryKeys, ", "))
	}
	actualColumns, err := postgreSQLTableColumns(ctx, db, schemaName, tableName)
	if err != nil {
		return postgreSQLCDCReleaseError("读取表字段失败：%v", err)
	}
	if missing := missingPostgreSQLColumns(table.Columns, actualColumns); len(missing) > 0 {
		return postgreSQLCDCReleaseError("表 %q 缺少平台保存的字段 (%s)；SQL 渲染会引用不存在的列，请重新探表并更新任务后再发布", qualified, strings.Join(missing, ", "))
	}

	var replicaIdentity string
	if err := db.QueryRowContext(ctx, `
		SELECT c.relreplident::text
		FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2
	`, schemaName, tableName).Scan(&replicaIdentity); err != nil {
		return postgreSQLCDCReleaseError("读取 REPLICA IDENTITY 失败：%v", err)
	}
	replicaIdentity = strings.TrimSpace(replicaIdentity)
	if replicaIdentity == "n" || replicaIdentity == "" {
		return postgreSQLCDCReleaseError("表 %q 的 REPLICA IDENTITY 为 NOTHING；UPDATE/DELETE 会缺少旧主键值，请改为 DEFAULT 或 FULL", qualified)
	}
	if replicaIdentity != "d" && replicaIdentity != "f" && replicaIdentity != "i" {
		return postgreSQLCDCReleaseError("表 %q 的 REPLICA IDENTITY 值 %q 不受支持；请使用 DEFAULT、FULL 或 USING INDEX", qualified, replicaIdentity)
	}
	if replicaIdentity == "i" {
		identityColumns, err := postgreSQLReplicaIdentityIndexColumns(ctx, db, schemaName, tableName)
		if err != nil {
			return postgreSQLCDCReleaseError("读取 REPLICA IDENTITY 索引失败：%v", err)
		}
		identitySet := map[string]bool{}
		for _, column := range identityColumns {
			identitySet[normalizedColumnKey(column)] = true
		}
		for _, key := range primaryKeys {
			if !identitySet[normalizedColumnKey(key)] {
				return postgreSQLCDCReleaseError("表 %q 的 REPLICA IDENTITY USING INDEX 不包含主键列 %q；UPDATE/DELETE 会缺少旧主键值，请改为 DEFAULT/FULL 或使用包含全部主键的索引", qualified, key)
			}
		}
	}

	if err := checkPostgreSQLPublication(ctx, db, job.CDC.PublicationName, schemaName, tableName, qualified, table.Columns); err != nil {
		return err
	}
	if err := checkPostgreSQLReplicationSlots(ctx, db, job, maxReplicationSlots, databaseName, schemaName, tableName, priorIdentity, hasPriorRelease); err != nil {
		return err
	}
	return nil
}

func checkPostgreSQLPublication(ctx context.Context, db *sql.DB, publicationName, schemaName, tableName, qualified string, requiredColumns []domain.SourceColumn) error {
	var allTables, insert, update, delete bool
	err := db.QueryRowContext(ctx, `
		SELECT puballtables, pubinsert, pubupdate, pubdelete
		FROM pg_catalog.pg_publication
		WHERE pubname = $1
	`, publicationName).Scan(&allTables, &insert, &update, &delete)
	if err == sql.ErrNoRows {
		return postgreSQLCDCReleaseError("publication %q 不存在。平台不会自动创建或修改 publication，请由 DBA 预先执行 CREATE PUBLICATION ... FOR TABLE %s", publicationName, qualified)
	}
	if err != nil {
		return postgreSQLCDCReleaseError("读取 publication %q 失败：%v", publicationName, err)
	}
	if !insert || !update || !delete {
		return postgreSQLCDCReleaseError("publication %q 未同时发布 INSERT/UPDATE/DELETE（当前 insert=%t update=%t delete=%t）", publicationName, insert, update, delete)
	}
	if allTables {
		return nil
	}
	var rowFilter, attNames sql.NullString
	err = db.QueryRowContext(ctx, `
		SELECT to_jsonb(pt)->>'rowfilter', to_jsonb(pt)->'attnames'
		FROM pg_catalog.pg_publication_tables pt
		WHERE pt.pubname = $1 AND pt.schemaname = $2 AND pt.tablename = $3
	`, publicationName, schemaName, tableName).Scan(&rowFilter, &attNames)
	if err == sql.ErrNoRows {
		return postgreSQLCDCReleaseError("publication %q 不包含表 %s。平台不会自动修改 publication，请由 DBA 执行 ALTER PUBLICATION %s ADD TABLE %s", publicationName, qualified, publicationName, qualified)
	}
	if err != nil {
		return postgreSQLCDCReleaseError("检查 publication %q 表覆盖失败：%v", publicationName, err)
	}
	if rowFilter.Valid && strings.TrimSpace(rowFilter.String) != "" {
		return postgreSQLCDCReleaseError("publication %q 对表 %s 设置了行过滤条件（rowfilter=%q）；首次快照会包含全部行而增量只复制过滤后的行，导致快照与增量不一致，请由 DBA 移除行过滤或使用独立的 publication", publicationName, qualified, rowFilter.String)
	}
	if attNames.Valid && strings.TrimSpace(attNames.String) != "" {
		var publishedColumns []string
		if err := json.Unmarshal([]byte(attNames.String), &publishedColumns); err != nil {
			return postgreSQLCDCReleaseError("解析 publication %q 对表 %s 的列清单失败：%v", publicationName, qualified, err)
		}
		if missing := missingPostgreSQLColumns(requiredColumns, publishedColumns); len(missing) > 0 {
			return postgreSQLCDCReleaseError("publication %q 对表 %s 只发布了部分字段，缺少任务需要的列 (%s)；首次快照与增量数据会不一致，请由 DBA 让 publication 发布全部字段（移除列清单）或包含所需列", publicationName, qualified, strings.Join(missing, ", "))
		}
	}
	return nil
}

func checkPostgreSQLReplicationSlots(
	ctx context.Context,
	db *sql.DB,
	job domain.SyncJob,
	maxReplicationSlots int,
	databaseName string,
	schemaName string,
	tableName string,
	priorIdentity postgreSQLCDCSourceIdentity,
	hasPriorRelease bool,
) error {
	baseSlot := strings.TrimSpace(job.CDC.SlotName)
	if baseSlot == "" {
		return postgreSQLCDCReleaseError("任务缺少稳定 slotName")
	}
	parallelism := job.Resources.Parallelism
	if parallelism < 1 {
		parallelism = 1
	}
	if tooLongName, ok := postgreSQLCDCSlotNameTooLong(baseSlot, parallelism); ok {
		return postgreSQLCDCReleaseError("复制槽 %q 加上增量快照后缀后超过 PostgreSQL 63 字符上限；请缩短 slotName 或降低并行度", tooLongName)
	}
	expected := make(map[string]bool, parallelism+1)
	for _, name := range postgreSQLCDCSlotNames(baseSlot, parallelism) {
		expected[name] = true
	}
	ownsExistingSlots := hasPriorRelease &&
		priorIdentity.ownsSlots(baseSlot, databaseName, schemaName, tableName)

	rows, err := db.QueryContext(ctx, `
		SELECT slot_name, COALESCE(plugin, ''), COALESCE(database, ''), active, active_pid
		FROM pg_catalog.pg_replication_slots
		ORDER BY slot_name ASC
	`)
	if err != nil {
		return postgreSQLCDCReleaseError("检查复制槽失败：%v", err)
	}
	defer rows.Close()
	totalSlots := 0
	ownedSlots := 0
	for rows.Next() {
		var slotName, plugin, slotDatabase string
		var active bool
		var activePID sql.NullInt64
		if err := rows.Scan(&slotName, &plugin, &slotDatabase, &active, &activePID); err != nil {
			return postgreSQLCDCReleaseError("读取复制槽失败：%v", err)
		}
		totalSlots++
		owned := ownsExistingSlots && postgreSQLCDCOwnedSlot(baseSlot, slotName)
		if owned {
			ownedSlots++
		}
		if !expected[slotName] {
			continue
		}
		if !owned {
			return postgreSQLCDCReleaseError(
				"复制槽 %q 已存在，但不属于本任务的历史发布；首次发布或恢复不会复用他人的空闲槽，请由 DBA 确认归属或改用独立槽名（任务槽名 %q，并行度 %d）",
				slotName, baseSlot, parallelism)
		}
		if active {
			return postgreSQLCDCReleaseError("复制槽 %q 正在被 pid %d 占用；请先停止占用该槽的任务，平台不会抢占或删除他人复制槽", slotName, activePID.Int64)
		}
		if !strings.EqualFold(strings.TrimSpace(plugin), "pgoutput") {
			return postgreSQLCDCReleaseError("复制槽 %q 的 plugin 为 %q，PostgreSQL CDC 要求 pgoutput", slotName, plugin)
		}
		if strings.TrimSpace(slotDatabase) != strings.TrimSpace(databaseName) {
			return postgreSQLCDCReleaseError("复制槽 %q 属于数据库 %q，与任务数据库 %q 不一致；请使用独立复制槽", slotName, slotDatabase, databaseName)
		}
	}
	if err := rows.Err(); err != nil {
		return postgreSQLCDCReleaseError("遍历复制槽失败：%v", err)
	}

	requiredSlots := 1 + parallelism
	shortfall := requiredSlots - ownedSlots
	if shortfall < 0 {
		shortfall = 0
	}
	if totalSlots+shortfall > maxReplicationSlots {
		return postgreSQLCDCReleaseError(
			"复制槽容量不足：max_replication_slots=%d，当前已用 %d（其中属于本任务 %d 个），任务需要 1 个全局主槽 + %d 个增量快照槽 = %d 个，还需 %d 个；请调大 max_replication_slots 或减少任务并行度（槽名以 %q 及 %q_0 等后缀隔离）",
			maxReplicationSlots, totalSlots, ownedSlots, parallelism, requiredSlots, shortfall, baseSlot, baseSlot)
	}
	return nil
}

func postgreSQLCDCPrimaryKeys(ctx context.Context, db *sql.DB, schemaName, tableName string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT a.attname
		FROM pg_catalog.pg_index i
		JOIN pg_catalog.pg_class c ON c.oid = i.indrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		CROSS JOIN LATERAL unnest(i.indkey::int2[]) WITH ORDINALITY AS k(attnum, ord)
		JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum = k.attnum
		WHERE i.indisprimary AND n.nspname = $1 AND c.relname = $2
		ORDER BY k.ord ASC
	`, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func postgreSQLReplicaIdentityIndexColumns(ctx context.Context, db *sql.DB, schemaName, tableName string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT a.attname
		FROM pg_catalog.pg_index i
		JOIN pg_catalog.pg_class c ON c.oid = i.indrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		CROSS JOIN LATERAL unnest(i.indkey::int2[]) WITH ORDINALITY AS k(attnum, ord)
		JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum = k.attnum
		WHERE i.indisreplident AND n.nspname = $1 AND c.relname = $2
		ORDER BY k.ord ASC
	`, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err != nil {
			return nil, err
		}
		columns = append(columns, column)
	}
	return columns, rows.Err()
}

func postgreSQLTableColumns(ctx context.Context, db *sql.DB, schemaName, tableName string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT a.attname
		FROM pg_catalog.pg_attribute a
		JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum ASC
	`, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err != nil {
			return nil, err
		}
		columns = append(columns, column)
	}
	return columns, rows.Err()
}

// samePostgreSQLColumnSequence compares the live primary key with the saved
// metadata used by SQL rendering. Order matters because it defines the Flink
// PRIMARY KEY column order.
func samePostgreSQLColumnSequence(saved []string, actual []string) bool {
	if len(saved) != len(actual) {
		return false
	}
	for index := range saved {
		if !strings.EqualFold(strings.TrimSpace(saved[index]), strings.TrimSpace(actual[index])) {
			return false
		}
	}
	return true
}

func missingPostgreSQLColumns(saved []domain.SourceColumn, actual []string) []string {
	actualSet := make(map[string]bool, len(actual))
	for _, column := range actual {
		actualSet[normalizedColumnKey(column)] = true
	}
	missing := make([]string, 0)
	for _, column := range saved {
		name := strings.TrimSpace(column.Name)
		if name == "" {
			continue
		}
		if !actualSet[normalizedColumnKey(name)] {
			missing = append(missing, name)
		}
	}
	return missing
}

func scanPostgreSQLIntSetting(ctx context.Context, db *sql.DB, name string, target *int) error {
	var raw string
	if err := db.QueryRowContext(ctx, "SHOW "+name).Scan(&raw); err != nil {
		return err
	}
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	*target = value
	return nil
}

func postgreSQLCDCReleaseError(format string, args ...any) error {
	return fmt.Errorf("PostgreSQL CDC 发布前检查失败："+format, args...)
}
