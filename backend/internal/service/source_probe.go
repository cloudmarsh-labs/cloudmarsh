package service

import (
	"context"
	"crypto/sha1"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	clickhouse "github.com/ClickHouse/clickhouse-go/v2"
	mysqlDriver "github.com/go-sql-driver/mysql"

	"lakehouse-platform/backend/internal/domain"
)

type sourceProbe interface {
	Ping(context.Context) error
	Discover(context.Context) ([]domain.SourceTable, error)
}

type mysqlSourceProbe struct {
	source domain.SourceInstance
}

type clickHouseSourceProbe struct {
	source domain.SourceInstance
}

type noDeadlineContext struct {
	context.Context
}

func (c noDeadlineContext) Deadline() (time.Time, bool) {
	return time.Time{}, false
}

func newSourceProbe(source domain.SourceInstance) (sourceProbe, error) {
	switch source.Type {
	case domain.SourceTypeMySQL:
		return mysqlSourceProbe{source: source}, nil
	case domain.SourceTypeClickHouse:
		return clickHouseSourceProbe{source: source}, nil
	default:
		return nil, fmt.Errorf("unsupported source type: %s", source.Type)
	}
}

func (p mysqlSourceProbe) Ping(ctx context.Context) error {
	db, err := p.open()
	if err != nil {
		return err
	}
	defer db.Close()

	return db.PingContext(ctx)
}

func (p mysqlSourceProbe) Discover(ctx context.Context) ([]domain.SourceTable, error) {
	db, err := p.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	tableRows, err := db.QueryContext(ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = ? AND table_type = 'BASE TABLE'
		ORDER BY table_name ASC
	`, p.source.DatabaseName)
	if err != nil {
		return nil, fmt.Errorf("query mysql tables: %w", err)
	}
	defer tableRows.Close()

	now := time.Now()
	tableMap := make(map[string]*domain.SourceTable)
	order := make([]string, 0)
	pkMap := make(map[string][]string)

	for tableRows.Next() {
		var tableName string
		if err := tableRows.Scan(&tableName); err != nil {
			return nil, fmt.Errorf("scan mysql table: %w", err)
		}
		tableMap[tableName] = &domain.SourceTable{
			ID:               stableTableID(p.source.ID, tableName),
			SourceID:         p.source.ID,
			DatabaseName:     p.source.DatabaseName,
			TableName:        tableName,
			Columns:          []domain.SourceColumn{},
			Indexes:          []domain.SourceIndex{},
			LastDiscoveredAt: now,
		}
		order = append(order, tableName)
	}
	if err := tableRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql tables: %w", err)
	}

	columnRows, err := db.QueryContext(ctx, `
		SELECT table_name, column_name, column_type, is_nullable, column_key, column_comment
		FROM information_schema.columns
		WHERE table_schema = ?
		ORDER BY table_name ASC, ordinal_position ASC
	`, p.source.DatabaseName)
	if err != nil {
		return nil, fmt.Errorf("query mysql columns: %w", err)
	}
	defer columnRows.Close()

	for columnRows.Next() {
		var (
			tableName  string
			columnName string
			columnType string
			isNullable string
			columnKey  string
			comment    string
		)
		if err := columnRows.Scan(&tableName, &columnName, &columnType, &isNullable, &columnKey, &comment); err != nil {
			return nil, fmt.Errorf("scan mysql column: %w", err)
		}

		table, exists := tableMap[tableName]
		if !exists {
			table = &domain.SourceTable{
				ID:               stableTableID(p.source.ID, tableName),
				SourceID:         p.source.ID,
				DatabaseName:     p.source.DatabaseName,
				TableName:        tableName,
				Columns:          []domain.SourceColumn{},
				Indexes:          []domain.SourceIndex{},
				LastDiscoveredAt: now,
			}
			tableMap[tableName] = table
			order = append(order, tableName)
		}

		isPrimaryKey := strings.EqualFold(columnKey, "PRI")
		table.Columns = append(table.Columns, domain.SourceColumn{
			Name:         columnName,
			DataType:     columnType,
			Nullable:     strings.EqualFold(isNullable, "YES"),
			IsPrimaryKey: isPrimaryKey,
			Comment:      strings.TrimSpace(comment),
		})
		if isPrimaryKey {
			pkMap[tableName] = append(pkMap[tableName], columnName)
		}
	}
	if err := columnRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql columns: %w", err)
	}

	for _, tableName := range order {
		table := tableMap[tableName]
		if table == nil {
			continue
		}

		indexes, err := p.discoverMySQLIndexes(ctx, db, tableName)
		if err != nil {
			return nil, err
		}
		table.Indexes = indexes
	}

	return finalizeDiscoveredTables(order, tableMap, pkMap), nil
}

func (p mysqlSourceProbe) open() (*sql.DB, error) {
	cfg := mysqlDriver.NewConfig()
	cfg.User = p.source.Username
	cfg.Passwd = p.source.Password
	cfg.Net = "tcp"
	cfg.Addr = fmt.Sprintf("%s:%d", p.source.Host, p.source.Port)
	cfg.DBName = p.source.DatabaseName
	cfg.ParseTime = true
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = 10 * time.Second
	cfg.WriteTimeout = 10 * time.Second
	cfg.Params = map[string]string{
		"charset": "utf8mb4",
	}

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("open mysql connection: %w", err)
	}
	configureProbePool(db)
	return db, nil
}

func (p clickHouseSourceProbe) Ping(ctx context.Context) error {
	return p.withDB(ctx, func(*sql.DB) error {
		return nil
	})
}

func (p clickHouseSourceProbe) Discover(ctx context.Context) ([]domain.SourceTable, error) {
	attempts := clickHouseDiscoveryAttempts()
	discoveries := make([][]domain.SourceTable, 0, attempts)
	for attempt := 0; attempt < attempts; attempt++ {
		tables, err := p.discoverOnce(ctx)
		if err != nil {
			return nil, err
		}
		discoveries = append(discoveries, tables)
	}
	return mergeDiscoveredTableSamples(discoveries), nil
}

func clickHouseDiscoveryAttempts() int {
	return 3
}

func (p clickHouseSourceProbe) discoverOnce(ctx context.Context) ([]domain.SourceTable, error) {
	var tables []domain.SourceTable
	queryCtx := clickHouseProbeContext(ctx)
	err := p.withDB(ctx, func(db *sql.DB) error {
		tableRows, err := db.QueryContext(queryCtx, `
			SELECT name, primary_key, sorting_key
			FROM system.tables
			WHERE database = ? AND is_temporary = 0
			ORDER BY name ASC
		`, p.source.DatabaseName)
		if err != nil {
			return fmt.Errorf("query clickhouse tables: %w", err)
		}
		defer tableRows.Close()

		now := time.Now()
		tableMap := make(map[string]*domain.SourceTable)
		order := make([]string, 0)
		pkMap := make(map[string][]string)

		for tableRows.Next() {
			var (
				tableName  string
				primaryKey string
				sortingKey string
			)
			if err := tableRows.Scan(&tableName, &primaryKey, &sortingKey); err != nil {
				return fmt.Errorf("scan clickhouse table: %w", err)
			}
			table := &domain.SourceTable{
				ID:               stableTableID(p.source.ID, tableName),
				SourceID:         p.source.ID,
				DatabaseName:     p.source.DatabaseName,
				TableName:        tableName,
				Columns:          []domain.SourceColumn{},
				Indexes:          buildClickHouseKeyIndexes(primaryKey, sortingKey),
				LastDiscoveredAt: now,
			}
			tableMap[tableName] = table
			order = append(order, tableName)
		}
		if err := tableRows.Err(); err != nil {
			return fmt.Errorf("iterate clickhouse tables: %w", err)
		}

		columnRows, hasColumnComment, err := queryClickHouseColumns(queryCtx, db, p.source.DatabaseName)
		if err != nil {
			return fmt.Errorf("query clickhouse columns: %w", err)
		}
		defer columnRows.Close()

		for columnRows.Next() {
			var (
				tableName    string
				columnName   string
				columnType   string
				isPrimaryKey uint8
				comment      string
			)
			if hasColumnComment {
				if err := columnRows.Scan(&tableName, &columnName, &columnType, &isPrimaryKey, &comment); err != nil {
					return fmt.Errorf("scan clickhouse column: %w", err)
				}
			} else {
				if err := columnRows.Scan(&tableName, &columnName, &columnType, &isPrimaryKey); err != nil {
					return fmt.Errorf("scan clickhouse column: %w", err)
				}
			}

			table, exists := tableMap[tableName]
			if !exists {
				table = &domain.SourceTable{
					ID:               stableTableID(p.source.ID, tableName),
					SourceID:         p.source.ID,
					DatabaseName:     p.source.DatabaseName,
					TableName:        tableName,
					Columns:          []domain.SourceColumn{},
					Indexes:          []domain.SourceIndex{},
					LastDiscoveredAt: now,
				}
				tableMap[tableName] = table
				order = append(order, tableName)
			}

			table.Columns = append(table.Columns, domain.SourceColumn{
				Name:         columnName,
				DataType:     columnType,
				Nullable:     clickHouseTypeNullable(columnType),
				IsPrimaryKey: isPrimaryKey == 1,
				Comment:      strings.TrimSpace(comment),
			})
			if isPrimaryKey == 1 {
				pkMap[tableName] = append(pkMap[tableName], columnName)
			}
		}
		if err := columnRows.Err(); err != nil {
			return fmt.Errorf("iterate clickhouse columns: %w", err)
		}

		skippingIndexRows, err := db.QueryContext(queryCtx, `
			SELECT table, name, type, expr
			FROM system.data_skipping_indices
			WHERE database = ?
			ORDER BY table ASC, name ASC
		`, p.source.DatabaseName)
		if err != nil {
			if !isIgnorableClickHouseSkippingIndexError(err) {
				return fmt.Errorf("query clickhouse indexes: %w", err)
			}
		} else {
			defer skippingIndexRows.Close()
			for skippingIndexRows.Next() {
				var (
					tableName string
					indexName string
					indexType string
					expr      string
				)
				if err := skippingIndexRows.Scan(&tableName, &indexName, &indexType, &expr); err != nil {
					return fmt.Errorf("scan clickhouse index: %w", err)
				}

				table, exists := tableMap[tableName]
				if !exists {
					table = &domain.SourceTable{
						ID:               stableTableID(p.source.ID, tableName),
						SourceID:         p.source.ID,
						DatabaseName:     p.source.DatabaseName,
						TableName:        tableName,
						Columns:          []domain.SourceColumn{},
						Indexes:          []domain.SourceIndex{},
						LastDiscoveredAt: now,
					}
					tableMap[tableName] = table
					order = append(order, tableName)
				}

				table.Indexes = append(table.Indexes, domain.SourceIndex{
					Name:    indexName,
					Type:    strings.ToUpper(strings.TrimSpace(indexType)),
					Columns: parseExpressionList(expr),
					Unique:  false,
				})
			}
			if err := skippingIndexRows.Err(); err != nil {
				return fmt.Errorf("iterate clickhouse indexes: %w", err)
			}
		}

		tables = finalizeDiscoveredTables(order, tableMap, pkMap)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return tables, nil
}

func mergeDiscoveredTableSamples(samples [][]domain.SourceTable) []domain.SourceTable {
	tableMap := make(map[string]domain.SourceTable)
	order := make([]string, 0)
	for _, tables := range samples {
		for _, table := range tables {
			key := table.DatabaseName + "." + table.TableName
			existing, exists := tableMap[key]
			if !exists {
				tableMap[key] = table
				order = append(order, key)
				continue
			}
			if len(existing.Columns) == 0 && len(table.Columns) > 0 {
				existing.Columns = table.Columns
			}
			if len(existing.Indexes) == 0 && len(table.Indexes) > 0 {
				existing.Indexes = table.Indexes
			}
			if existing.PrimaryKey == "" && table.PrimaryKey != "" {
				existing.PrimaryKey = table.PrimaryKey
			}
			if existing.UpdateColumn == "" && table.UpdateColumn != "" {
				existing.UpdateColumn = table.UpdateColumn
			}
			if table.LastDiscoveredAt.After(existing.LastDiscoveredAt) {
				existing.LastDiscoveredAt = table.LastDiscoveredAt
			}
			tableMap[key] = existing
		}
	}

	sort.Slice(order, func(i, j int) bool {
		left := tableMap[order[i]]
		right := tableMap[order[j]]
		if left.DatabaseName != right.DatabaseName {
			return left.DatabaseName < right.DatabaseName
		}
		return left.TableName < right.TableName
	})

	tables := make([]domain.SourceTable, 0, len(order))
	for _, key := range order {
		tables = append(tables, tableMap[key])
	}
	return tables
}

func queryClickHouseColumns(ctx context.Context, db *sql.DB, database string) (*sql.Rows, bool, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT table, name, type, is_in_primary_key, comment
		FROM system.columns
		WHERE database = ?
		ORDER BY table ASC, position ASC
	`, database)
	if err == nil {
		return rows, true, nil
	}
	if !isIgnorableClickHouseColumnCommentError(err) {
		return nil, false, err
	}

	rows, fallbackErr := db.QueryContext(ctx, `
		SELECT table, name, type, is_in_primary_key
		FROM system.columns
		WHERE database = ?
		ORDER BY table ASC, position ASC
	`, database)
	return rows, false, fallbackErr
}

func (p clickHouseSourceProbe) withDB(ctx context.Context, fn func(*sql.DB) error) error {
	var lastErr error
	probeCtx := clickHouseProbeContext(ctx)
	for _, protocol := range p.protocolCandidates() {
		db, err := p.open(protocol)
		if err != nil {
			lastErr = err
			continue
		}

		if err := db.PingContext(probeCtx); err != nil {
			_ = db.Close()
			lastErr = err
			continue
		}

		err = fn(db)
		_ = db.Close()
		if err != nil {
			return err
		}
		return nil
	}

	if lastErr != nil && strings.Contains(lastErr.Error(), "unexpected packet [72]") {
		return fmt.Errorf("clickhouse 握手失败，当前端口更像 HTTP 端口，请确认填写 8123/8443（HTTP）还是 9000/9440（native）: %w", lastErr)
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("open clickhouse connection: no available protocol")
}

func (p clickHouseSourceProbe) open(protocol clickhouse.Protocol) (*sql.DB, error) {
	options := &clickhouse.Options{
		Addr: []string{fmt.Sprintf("%s:%d", p.source.Host, p.source.Port)},
		Auth: clickhouse.Auth{
			Database: p.source.DatabaseName,
			Username: p.source.Username,
			Password: p.source.Password,
		},
		Protocol:    protocol,
		DialTimeout: 5 * time.Second,
		ReadTimeout: 20 * time.Second,
	}
	if tlsConfig := p.tlsConfig(protocol); tlsConfig != nil {
		options.TLS = tlsConfig
	}

	db := clickhouse.OpenDB(options)
	configureProbePool(db)
	return db, nil
}

func (p clickHouseSourceProbe) protocolCandidates() []clickhouse.Protocol {
	switch domain.ClickHouseProtocol(strings.ToLower(strings.TrimSpace(p.source.Protocol))) {
	case domain.ClickHouseProtocolHTTP:
		return []clickhouse.Protocol{clickhouse.HTTP}
	case domain.ClickHouseProtocolNative:
		return []clickhouse.Protocol{clickhouse.Native}
	}

	switch p.source.Port {
	case 8123, 8443:
		return []clickhouse.Protocol{clickhouse.HTTP, clickhouse.Native}
	case 9000, 9440:
		return []clickhouse.Protocol{clickhouse.Native, clickhouse.HTTP}
	default:
		return []clickhouse.Protocol{clickhouse.Native, clickhouse.HTTP}
	}
}

func (p clickHouseSourceProbe) tlsConfig(protocol clickhouse.Protocol) *tls.Config {
	if (protocol == clickhouse.HTTP && p.source.Port == 8443) || (protocol == clickhouse.Native && p.source.Port == 9440) {
		return &tls.Config{}
	}
	return nil
}

func clickHouseProbeContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		return ctx
	}
	return noDeadlineContext{Context: ctx}
}

func configureProbePool(db *sql.DB) {
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(time.Minute)
}

func finalizeDiscoveredTables(order []string, tableMap map[string]*domain.SourceTable, pkMap map[string][]string) []domain.SourceTable {
	tables := make([]domain.SourceTable, 0, len(order))
	for _, tableName := range order {
		table := tableMap[tableName]
		if table == nil {
			continue
		}
		if table.Columns == nil {
			table.Columns = []domain.SourceColumn{}
		}
		if table.Indexes == nil {
			table.Indexes = []domain.SourceIndex{}
		}
		table.PrimaryKey = strings.Join(pkMap[tableName], ",")
		table.UpdateColumn = detectUpdateColumn(table.Columns)
		tables = append(tables, *table)
	}
	return tables
}

func detectUpdateColumn(columns []domain.SourceColumn) string {
	preferredNames := []string{
		"updated_at",
		"update_time",
		"updated_time",
		"modify_time",
		"modified_at",
		"modified_time",
		"gmt_modified",
		"last_modified",
		"event_time",
		"ts",
	}

	for _, preferred := range preferredNames {
		for _, column := range columns {
			if strings.EqualFold(column.Name, preferred) {
				return column.Name
			}
		}
	}

	for _, column := range columns {
		name := strings.ToLower(column.Name)
		dataType := strings.ToLower(column.DataType)
		if (strings.Contains(name, "time") || strings.Contains(name, "date")) &&
			(strings.Contains(dataType, "time") || strings.Contains(dataType, "date")) {
			return column.Name
		}
	}

	return ""
}

func clickHouseTypeNullable(dataType string) bool {
	normalized := strings.ReplaceAll(strings.ToLower(dataType), " ", "")
	return strings.Contains(normalized, "nullable(")
}

func normalizeMySQLIndexType(indexName, indexType string) string {
	if strings.EqualFold(indexName, "PRIMARY") {
		return "PRIMARY"
	}
	normalized := strings.ToUpper(strings.TrimSpace(indexType))
	if normalized == "" {
		return "INDEX"
	}
	return normalized
}

func buildClickHouseKeyIndexes(primaryKey, sortingKey string) []domain.SourceIndex {
	indexes := make([]domain.SourceIndex, 0, 2)

	primaryColumns := parseExpressionList(primaryKey)
	if len(primaryColumns) > 0 {
		indexes = append(indexes, domain.SourceIndex{
			Name:    "PRIMARY",
			Type:    "PRIMARY_KEY",
			Columns: primaryColumns,
			Unique:  false,
		})
	}

	sortingColumns := parseExpressionList(sortingKey)
	if len(sortingColumns) > 0 && !sameStringSlice(primaryColumns, sortingColumns) {
		indexes = append(indexes, domain.SourceIndex{
			Name:    "ORDER_BY",
			Type:    "SORTING_KEY",
			Columns: sortingColumns,
			Unique:  false,
		})
	}

	return indexes
}

func isIgnorableClickHouseSkippingIndexError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "data_skipping_indices") &&
		(strings.Contains(message, "doesn't exist") ||
			strings.Contains(message, "does not exist") ||
			strings.Contains(message, "unknown table") ||
			strings.Contains(message, "unknown identifier"))
}

func isIgnorableClickHouseColumnCommentError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "comment") &&
		(strings.Contains(message, "unknown identifier") ||
			strings.Contains(message, "missing columns") ||
			strings.Contains(message, "not found"))
}

func sameStringSlice(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if strings.TrimSpace(left[i]) != strings.TrimSpace(right[i]) {
			return false
		}
	}
	return true
}

func parseExpressionList(expr string) []string {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "tuple()" {
		return nil
	}

	parts := make([]string, 0)
	var builder strings.Builder
	depth := 0
	var quote rune

	for _, char := range expr {
		switch char {
		case '\'', '"', '`':
			if quote == 0 {
				quote = char
			} else if quote == char {
				quote = 0
			}
			builder.WriteRune(char)
		case '(':
			if quote == 0 {
				depth++
			}
			builder.WriteRune(char)
		case ')':
			if quote == 0 && depth > 0 {
				depth--
			}
			builder.WriteRune(char)
		case ',':
			if quote == 0 && depth == 0 {
				part := strings.TrimSpace(builder.String())
				if part != "" {
					parts = append(parts, cleanExpressionToken(part))
				}
				builder.Reset()
				continue
			}
			builder.WriteRune(char)
		default:
			builder.WriteRune(char)
		}
	}

	last := strings.TrimSpace(builder.String())
	if last != "" {
		parts = append(parts, cleanExpressionToken(last))
	}
	if len(parts) == 0 {
		return []string{cleanExpressionToken(expr)}
	}
	return parts
}

func cleanExpressionToken(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "`")
	value = strings.Trim(value, "\"")
	return value
}

func (p mysqlSourceProbe) discoverMySQLIndexes(ctx context.Context, db *sql.DB, tableName string) ([]domain.SourceIndex, error) {
	query := fmt.Sprintf("SHOW INDEX FROM `%s` FROM `%s`", escapeMySQLIdentifier(tableName), escapeMySQLIdentifier(p.source.DatabaseName))
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("show mysql index for %s: %w", tableName, err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("read mysql index columns for %s: %w", tableName, err)
	}

	type mysqlIndexRow struct {
		IndexName string
		Column    string
		IndexType string
		NonUnique string
	}

	indexPosMap := make(map[string]int)
	indexes := make([]domain.SourceIndex, 0)

	for rows.Next() {
		rowValues, err := scanSQLRow(columns, rows)
		if err != nil {
			return nil, fmt.Errorf("scan mysql index for %s: %w", tableName, err)
		}

		row := mysqlIndexRow{
			IndexName: firstNonEmptyLookup(rowValues, "Key_name", "key_name"),
			Column:    firstNonEmptyLookup(rowValues, "Column_name", "column_name"),
			IndexType: firstNonEmptyLookup(rowValues, "Index_type", "index_type"),
			NonUnique: firstNonEmptyLookup(rowValues, "Non_unique", "non_unique"),
		}
		if row.IndexName == "" || strings.EqualFold(row.IndexName, "PRIMARY") {
			continue
		}

		indexPos, exists := indexPosMap[row.IndexName]
		if !exists {
			indexes = append(indexes, domain.SourceIndex{
				Name:    row.IndexName,
				Type:    normalizeMySQLIndexType(row.IndexName, row.IndexType),
				Columns: []string{},
				Unique:  strings.TrimSpace(row.NonUnique) == "0",
			})
			indexPos = len(indexes) - 1
			indexPosMap[row.IndexName] = indexPos
		}

		if strings.TrimSpace(row.Column) != "" {
			indexes[indexPos].Columns = append(indexes[indexPos].Columns, row.Column)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql index rows for %s: %w", tableName, err)
	}

	return indexes, nil
}

func scanSQLRow(columns []string, rows *sql.Rows) (map[string]string, error) {
	rawValues := make([]sql.NullString, len(columns))
	dest := make([]any, len(columns))
	for i := range rawValues {
		dest[i] = &rawValues[i]
	}

	if err := rows.Scan(dest...); err != nil {
		return nil, err
	}

	values := make(map[string]string, len(columns))
	for i, columnName := range columns {
		if rawValues[i].Valid {
			values[columnName] = rawValues[i].String
			continue
		}
		values[columnName] = ""
	}
	return values, nil
}

func firstNonEmptyLookup(values map[string]string, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key]; ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func escapeMySQLIdentifier(value string) string {
	return strings.ReplaceAll(value, "`", "``")
}

func stableTableID(sourceID, tableName string) string {
	replacer := strings.NewReplacer(".", "-", "`", "", "\"", "", " ", "-")
	id := fmt.Sprintf("%s-%s", sourceID, replacer.Replace(tableName))
	if len(id) <= 64 {
		return id
	}

	sum := sha1.Sum([]byte(sourceID + ":" + tableName))
	hash := hex.EncodeToString(sum[:])[:16]
	prefix := sourceID
	if len(prefix) > 40 {
		prefix = prefix[:40]
	}
	return fmt.Sprintf("%s-%s", strings.Trim(prefix, "-"), hash)
}
