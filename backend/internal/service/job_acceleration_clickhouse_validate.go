package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const accelerationClickHouseReplicaPath = "/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}"

type accelerationClickHouseTableState struct {
	Engine       string
	SortingKey   string
	PrimaryKey   string
	PartitionKey string
	EngineFull   string
}

type accelerationClickHouseColumnAddition struct {
	Column accelerationClickHouseColumn
	After  string
	First  bool
}

type accelerationClickHouseSchemaMismatchError struct {
	message string
}

func (e *accelerationClickHouseSchemaMismatchError) Error() string {
	return e.message
}

func accelerationClickHouseSchemaMismatchf(format string, args ...any) error {
	return &accelerationClickHouseSchemaMismatchError{message: fmt.Sprintf(format, args...)}
}

func isAccelerationClickHouseSchemaMismatch(err error) bool {
	var mismatch *accelerationClickHouseSchemaMismatchError
	return errors.As(err, &mismatch)
}

func canRebuildAccelerationClickHouseSchema(syncMode domain.SyncMode, err error) bool {
	return syncMode == domain.SyncModeOverwrite && isAccelerationClickHouseSchemaMismatch(err)
}

func ensureAccelerationClickHouseTables(
	ctx context.Context,
	target domain.SourceInstance,
	plan accelerationClickHousePlan,
	syncMode domain.SyncMode,
	truncate bool,
) error {
	if _, err := ensureAccelerationClickHouseSchema(ctx, target, plan); err != nil {
		if !canRebuildAccelerationClickHouseSchema(syncMode, err) {
			return err
		}
		if err := rebuildAccelerationClickHouseSchema(ctx, target, plan); err != nil {
			return err
		}
	}
	if truncate {
		client := newClickHouseSQLClient(target, target.DatabaseName)
		if err := client.Exec(ctx, accelerationClickHouseTruncateDDL(plan)); err != nil {
			return fmt.Errorf("清空 ClickHouse 加速表失败: %w", err)
		}
	}
	return nil
}

func rebuildAccelerationClickHouseSchema(ctx context.Context, target domain.SourceInstance, plan accelerationClickHousePlan) error {
	client := newClickHouseSQLClient(target, target.DatabaseName)
	statements := append(accelerationClickHouseDropDDL(plan), accelerationClickHouseDDL(plan)...)
	if err := client.Exec(ctx, statements...); err != nil {
		return fmt.Errorf("重建 ClickHouse 加速表失败: %w", err)
	}
	if err := validateAccelerationClickHouseTables(ctx, client, plan); err != nil {
		return fmt.Errorf("重建 ClickHouse 加速表后校验失败: %w", err)
	}
	return nil
}

func ensureAccelerationClickHouseSchema(ctx context.Context, target domain.SourceInstance, plan accelerationClickHousePlan) (bool, error) {
	client := newClickHouseSQLClient(target, target.DatabaseName)
	localExisted, err := accelerationClickHouseTableExists(ctx, client, plan.Database, plan.LocalTable)
	if err != nil {
		return false, err
	}
	if err := client.Exec(ctx, accelerationClickHouseDDL(plan)...); err != nil {
		return false, fmt.Errorf("创建 ClickHouse 加速表失败: %w", err)
	}
	if err := validateAccelerationClickHouseTableDefinitions(ctx, client, plan); err != nil {
		return false, err
	}
	localColumns, err := loadAccelerationClickHouseColumns(ctx, client, plan.Database, plan.LocalTable)
	if err != nil {
		return false, err
	}
	distributedColumns, err := loadAccelerationClickHouseColumns(ctx, client, plan.Database, plan.Table)
	if err != nil {
		return false, err
	}
	localAdditions, err := accelerationClickHouseColumnAdditions(plan.Database, plan.LocalTable, plan.Columns, localColumns)
	if err != nil {
		return false, err
	}
	distributedAdditions, err := accelerationClickHouseColumnAdditions(plan.Database, plan.Table, plan.Columns, distributedColumns)
	if err != nil {
		return false, err
	}
	if err := applyAccelerationClickHouseColumnAdditions(ctx, client, plan.Database, plan.LocalTable, localAdditions); err != nil {
		return false, err
	}
	if err := applyAccelerationClickHouseColumnAdditions(ctx, client, plan.Database, plan.Table, distributedAdditions); err != nil {
		return false, err
	}
	if err := validateAccelerationClickHouseTables(ctx, client, plan); err != nil {
		return false, err
	}
	return !localExisted || len(localAdditions) > 0, nil
}

func validateAccelerationClickHouseTables(ctx context.Context, client clickHouseSQLClient, plan accelerationClickHousePlan) error {
	if err := validateAccelerationClickHouseTableDefinitions(ctx, client, plan); err != nil {
		return err
	}
	localColumns, err := loadAccelerationClickHouseColumns(ctx, client, plan.Database, plan.LocalTable)
	if err != nil {
		return err
	}
	if err := validateAccelerationTableColumns(plan.Database, plan.LocalTable, plan.Columns, localColumns); err != nil {
		return err
	}
	distributedColumns, err := loadAccelerationClickHouseColumns(ctx, client, plan.Database, plan.Table)
	if err != nil {
		return err
	}
	return validateAccelerationTableColumns(plan.Database, plan.Table, plan.Columns, distributedColumns)
}

func validateAccelerationClickHouseTableDefinitions(ctx context.Context, client clickHouseSQLClient, plan accelerationClickHousePlan) error {
	local, err := loadAccelerationClickHouseTableState(ctx, client, plan.Database, plan.LocalTable)
	if err != nil {
		return err
	}
	if err := validateAccelerationLocalTableState(plan, local); err != nil {
		return err
	}

	distributed, err := loadAccelerationClickHouseTableState(ctx, client, plan.Database, plan.Table)
	if err != nil {
		return err
	}
	if distributed.Engine != "Distributed" {
		return accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 引擎为 %s，期望 Distributed", plan.Database, plan.Table, distributed.Engine)
	}
	if !distributedTableMatchesPlan(distributed.EngineFull, plan) {
		return accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 的 Distributed 目标与期望的 %s.%s 不一致", plan.Database, plan.Table, plan.Database, plan.LocalTable)
	}
	return nil
}

func accelerationClickHouseTableExists(ctx context.Context, client clickHouseSQLClient, database, table string) (bool, error) {
	var count uint64
	err := client.QueryRow(ctx, `
SELECT count()
FROM system.tables
WHERE database = ? AND name = ?`, func(row *sql.Row) error {
		return row.Scan(&count)
	}, database, table)
	if err != nil {
		return false, fmt.Errorf("检查 ClickHouse 表 %s.%s 失败: %w", database, table, err)
	}
	return count > 0, nil
}

func loadAccelerationClickHouseTableState(ctx context.Context, client clickHouseSQLClient, database, table string) (accelerationClickHouseTableState, error) {
	var state accelerationClickHouseTableState
	err := client.QueryRow(ctx, `
SELECT engine, sorting_key, primary_key, partition_key, engine_full
FROM system.tables
WHERE database = ? AND name = ?`, func(row *sql.Row) error {
		return row.Scan(&state.Engine, &state.SortingKey, &state.PrimaryKey, &state.PartitionKey, &state.EngineFull)
	}, database, table)
	if err != nil {
		return accelerationClickHouseTableState{}, fmt.Errorf("读取 ClickHouse 表 %s.%s 失败: %w", database, table, err)
	}
	return state, nil
}

func distributedTableMatchesPlan(engineFull string, plan accelerationClickHousePlan) bool {
	arguments := clickHouseFunctionArguments(engineFull, "Distributed")
	if len(arguments) < 3 {
		return false
	}
	return clickHouseStringArgument(arguments[1]) == plan.Database &&
		clickHouseStringArgument(arguments[2]) == plan.LocalTable
}

func clickHouseFunctionArguments(expression string, function string) []string {
	trimmed := strings.TrimSpace(expression)
	prefix := function + "("
	if !strings.HasPrefix(strings.ToLower(trimmed), strings.ToLower(prefix)) || !strings.HasSuffix(trimmed, ")") {
		return nil
	}
	body := strings.TrimSpace(trimmed[len(prefix) : len(trimmed)-1])
	if body == "" {
		return nil
	}

	arguments := make([]string, 0, 4)
	start := 0
	depth := 0
	quoted := byte(0)
	for index := 0; index < len(body); index++ {
		current := body[index]
		if quoted != 0 {
			if current == '\\' && index+1 < len(body) {
				index++
				continue
			}
			if current == quoted {
				if index+1 < len(body) && body[index+1] == quoted {
					index++
					continue
				}
				quoted = 0
			}
			continue
		}
		switch current {
		case '\'', '"':
			quoted = current
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				arguments = append(arguments, strings.TrimSpace(body[start:index]))
				start = index + 1
			}
		}
	}
	arguments = append(arguments, strings.TrimSpace(body[start:]))
	return arguments
}

func clickHouseStringArgument(value string) string {
	value = strings.TrimSpace(value)
	if len(value) < 2 || value[0] != '\'' || value[len(value)-1] != '\'' {
		return ""
	}
	value = value[1 : len(value)-1]
	value = strings.ReplaceAll(value, "''", "'")
	value = strings.ReplaceAll(value, "\\'", "'")
	return value
}

func loadAccelerationClickHouseColumns(ctx context.Context, client clickHouseSQLClient, database, table string) ([]accelerationClickHouseColumn, error) {
	columns := make([]accelerationClickHouseColumn, 0)
	err := client.Query(ctx, `
SELECT name, type
FROM system.columns
WHERE database = ? AND table = ?
ORDER BY position`, func(rows *sql.Rows) error {
		for rows.Next() {
			var column accelerationClickHouseColumn
			if err := rows.Scan(&column.Name, &column.ClickHouseType); err != nil {
				return err
			}
			columns = append(columns, column)
		}
		return nil
	}, database, table)
	if err != nil {
		return nil, fmt.Errorf("读取 ClickHouse 表 %s.%s 字段失败: %w", database, table, err)
	}
	return columns, nil
}

func validateAccelerationLocalTableState(plan accelerationClickHousePlan, table accelerationClickHouseTableState) error {
	expectedEngine := "ReplicatedMergeTree"
	if len(plan.IdentifierColumns) > 0 {
		expectedEngine = "ReplicatedReplacingMergeTree"
	}
	if table.Engine != expectedEngine {
		return accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 引擎为 %s，期望 %s", plan.Database, plan.LocalTable, table.Engine, expectedEngine)
	}
	expectedKey := strings.Join(quoteAccelerationIdentifiers(plan.IdentifierColumns), ",")
	if canonicalClickHouseExpression(table.SortingKey) != canonicalClickHouseExpression(expectedKey) {
		return accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s ORDER BY 与湖仓 identifier fields 不一致", plan.Database, plan.LocalTable)
	}
	if canonicalClickHouseExpression(table.PrimaryKey) != canonicalClickHouseExpression(expectedKey) {
		return accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s PRIMARY KEY 与湖仓 identifier fields 不一致", plan.Database, plan.LocalTable)
	}
	if canonicalClickHouseExpression(table.PartitionKey) != canonicalClickHouseExpression(plan.PartitionExpression) {
		return accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s PARTITION BY 与湖仓分区规则不一致", plan.Database, plan.LocalTable)
	}
	return nil
}

func applyAccelerationClickHouseColumnAdditions(
	ctx context.Context,
	client clickHouseSQLClient,
	database string,
	table string,
	additions []accelerationClickHouseColumnAddition,
) error {
	if len(additions) == 0 {
		return nil
	}
	statements := make([]string, 0, len(additions))
	for _, addition := range additions {
		statements = append(statements, accelerationClickHouseAddColumnDDL(database, table, addition))
	}
	if err := client.Exec(ctx, statements...); err != nil {
		return fmt.Errorf("同步 ClickHouse 表 %s.%s 新增字段失败: %w", database, table, err)
	}
	return nil
}

func accelerationClickHouseColumnAdditions(
	database string,
	table string,
	expected []accelerationClickHouseColumn,
	actual []accelerationClickHouseColumn,
) ([]accelerationClickHouseColumnAddition, error) {
	expectedByName := make(map[string]accelerationClickHouseColumn, len(expected))
	for _, column := range expected {
		expectedByName[column.Name] = column
	}
	actualByName := make(map[string]accelerationClickHouseColumn, len(actual))
	for _, column := range actual {
		planned, ok := expectedByName[column.Name]
		if !ok {
			return nil, accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 存在湖仓源表没有的字段 %q，不能自动演进", database, table, column.Name)
		}
		if normalizeClickHouseDDLType(column.ClickHouseType) != normalizeClickHouseDDLType(planned.ClickHouseType) {
			return nil, accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 字段 %s 类型为 %s，期望 %s，不能自动修改字段类型", database, table, column.Name, column.ClickHouseType, planned.ClickHouseType)
		}
		actualByName[column.Name] = column
	}

	existingInExpectedOrder := make([]string, 0, len(actual))
	for _, column := range expected {
		if _, ok := actualByName[column.Name]; ok {
			existingInExpectedOrder = append(existingInExpectedOrder, column.Name)
		}
	}
	if len(existingInExpectedOrder) != len(actual) {
		return nil, accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 字段定义不完整，不能自动演进", database, table)
	}
	for index, column := range actual {
		if existingInExpectedOrder[index] != column.Name {
			return nil, accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 字段顺序与湖仓源表不一致，不能自动调整已有字段顺序", database, table)
		}
	}

	additions := make([]accelerationClickHouseColumnAddition, 0, len(expected)-len(actual))
	for index, column := range expected {
		if _, ok := actualByName[column.Name]; ok {
			continue
		}
		addition := accelerationClickHouseColumnAddition{Column: column, First: index == 0}
		if index > 0 {
			addition.After = expected[index-1].Name
		}
		additions = append(additions, addition)
	}
	return additions, nil
}

func accelerationClickHouseAddColumnDDL(database, table string, addition accelerationClickHouseColumnAddition) string {
	position := " FIRST"
	if !addition.First {
		position = " AFTER " + quoteColumn(addition.After)
	}
	return fmt.Sprintf(
		"ALTER TABLE %s.%s ON CLUSTER '%s' ADD COLUMN IF NOT EXISTS %s %s%s",
		quoteColumn(database),
		quoteColumn(table),
		escapeSQLString(clickHouseClusterMacro),
		quoteColumn(addition.Column.Name),
		addition.Column.ClickHouseType,
		position,
	)
}

func validateAccelerationTableColumns(database, table string, expected, actual []accelerationClickHouseColumn) error {
	if len(actual) != len(expected) {
		return accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 字段数量为 %d，湖仓源表为 %d", database, table, len(actual), len(expected))
	}
	for index, planned := range expected {
		column := actual[index]
		if column.Name != planned.Name || normalizeClickHouseDDLType(column.ClickHouseType) != normalizeClickHouseDDLType(planned.ClickHouseType) {
			return accelerationClickHouseSchemaMismatchf("ClickHouse 表 %s.%s 字段 %d 为 %s %s，期望 %s %s", database, table, index+1, column.Name, column.ClickHouseType, planned.Name, planned.ClickHouseType)
		}
	}
	return nil
}
