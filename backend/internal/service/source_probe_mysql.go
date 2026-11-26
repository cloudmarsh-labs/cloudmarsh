package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"

	"lakehouse-platform/backend/internal/domain"
)

func (p mysqlSourceProbe) Ping(ctx context.Context) error {
	db, err := p.open()
	if err != nil {
		return err
	}
	defer db.Close()

	return db.PingContext(ctx)
}

func (p mysqlSourceProbe) DiscoverDatabases(ctx context.Context) ([]string, error) {
	db, err := p.openDatabase("")
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `
		SELECT schema_name
		FROM information_schema.schemata
		WHERE schema_name NOT IN ('information_schema', 'mysql', 'performance_schema', 'sys')
		ORDER BY schema_name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query mysql databases: %w", err)
	}
	defer rows.Close()

	databases := make([]string, 0)
	for rows.Next() {
		var databaseName string
		if err := rows.Scan(&databaseName); err != nil {
			return nil, fmt.Errorf("scan mysql database: %w", err)
		}
		databases = append(databases, databaseName)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql databases: %w", err)
	}
	return databases, nil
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
			ID:               stableTableIDForDatabase(p.source.ID, p.defaultDatabaseName, p.source.DatabaseName, tableName),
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
				ID:               stableTableIDForDatabase(p.source.ID, p.defaultDatabaseName, p.source.DatabaseName, tableName),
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
	return p.openDatabase(p.source.DatabaseName)
}

func (p mysqlSourceProbe) openDatabase(databaseName string) (*sql.DB, error) {
	cfg := mysqlDriver.NewConfig()
	cfg.User = p.source.Username
	cfg.Passwd = p.source.Password
	cfg.Net = "tcp"
	cfg.Addr = fmt.Sprintf("%s:%d", p.source.Host, p.source.Port)
	if p.source.Type == domain.SourceTypeDoris {
		cfg.Params = map[string]string{"charset": "utf8mb4"}
		cfg.AllowNativePasswords = true
	}
	cfg.DBName = strings.TrimSpace(databaseName)
	cfg.ParseTime = true
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = 10 * time.Second
	cfg.WriteTimeout = 10 * time.Second
	cfg.Params = map[string]string{
		"charset": "utf8mb4",
	}
	options, err := parseMySQLConnectionOptions(p.source.ConnectionOptions)
	if err != nil {
		return nil, err
	}
	for key, value := range options.values {
		switch key {
		case "charset":
			cfg.Params["charset"] = value
		case "parseTime":
			cfg.ParseTime = strings.EqualFold(value, "true")
		case "loc":
			location, err := time.LoadLocation(value)
			if err != nil {
				return nil, fmt.Errorf("invalid MySQL loc option: %w", err)
			}
			cfg.Loc = location
		case "timeout":
			duration, err := time.ParseDuration(value)
			if err != nil {
				return nil, fmt.Errorf("invalid MySQL timeout option: %w", err)
			}
			cfg.Timeout = duration
		case "readTimeout":
			duration, err := time.ParseDuration(value)
			if err != nil {
				return nil, fmt.Errorf("invalid MySQL readTimeout option: %w", err)
			}
			cfg.ReadTimeout = duration
		case "writeTimeout":
			duration, err := time.ParseDuration(value)
			if err != nil {
				return nil, fmt.Errorf("invalid MySQL writeTimeout option: %w", err)
			}
			cfg.WriteTimeout = duration
		case "tls":
			cfg.TLSConfig = value
		case "allowCleartextPasswords":
			cfg.AllowCleartextPasswords = strings.EqualFold(value, "true")
		}
	}

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("open mysql connection: %w", err)
	}
	configureProbePool(db)
	return db, nil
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

func escapeMySQLIdentifier(value string) string {
	return strings.ReplaceAll(value, "`", "``")
}
