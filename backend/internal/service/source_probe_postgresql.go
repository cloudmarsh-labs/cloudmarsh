package service

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"lakehouse-platform/backend/internal/domain"
)

func (p postgreSQLSourceProbe) open(databaseName string) (*sql.DB, error) {
	dsn, err := buildPostgreSQLDSN(p.source.Host, p.source.Port, databaseName, p.source.Username, p.source.Password, p.source.ConnectionOptions)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgresql connection: %w", err)
	}
	configureProbePool(db)
	return db, nil
}

func (p postgreSQLSourceProbe) Ping(ctx context.Context) error {
	db, err := p.open(p.source.DatabaseName)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.PingContext(ctx)
}

func (p postgreSQLSourceProbe) DiscoverDatabases(ctx context.Context) ([]string, error) {
	db, err := p.open(p.source.DatabaseName)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `
		SELECT datname
		FROM pg_database
		WHERE datallowconn = true AND datistemplate = false
		ORDER BY datname ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query postgresql databases: %w", err)
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var databaseName string
		if err := rows.Scan(&databaseName); err != nil {
			return nil, fmt.Errorf("scan postgresql database: %w", err)
		}
		result = append(result, databaseName)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate postgresql databases: %w", err)
	}
	return result, nil
}

func (p postgreSQLSourceProbe) Discover(ctx context.Context) ([]domain.SourceTable, error) {
	db, err := p.open(p.source.DatabaseName)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	now := time.Now()
	tableMap := map[string]*domain.SourceTable{}
	order := make([]string, 0)
	tableRows, err := db.QueryContext(ctx, `
		SELECT table_schema, table_name
		FROM information_schema.tables
		WHERE table_schema NOT IN ('pg_catalog', 'information_schema') AND table_type = 'BASE TABLE'
		ORDER BY table_schema ASC, table_name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query postgresql tables: %w", err)
	}
	for tableRows.Next() {
		var schemaName, rawTableName string
		if err := tableRows.Scan(&schemaName, &rawTableName); err != nil {
			tableRows.Close()
			return nil, fmt.Errorf("scan postgresql table: %w", err)
		}
		tableName := schemaName + "." + rawTableName
		tableMap[tableName] = &domain.SourceTable{
			ID:       stableTableIDForDatabase(p.source.ID, p.defaultDatabaseName, p.source.DatabaseName, tableName),
			SourceID: p.source.ID, DatabaseName: p.source.DatabaseName, TableName: tableName,
			Columns: []domain.SourceColumn{}, Indexes: []domain.SourceIndex{}, LastDiscoveredAt: now,
		}
		order = append(order, tableName)
	}
	if err := tableRows.Err(); err != nil {
		tableRows.Close()
		return nil, fmt.Errorf("iterate postgresql tables: %w", err)
	}
	tableRows.Close()

	columnRows, err := db.QueryContext(ctx, `
		SELECT table_schema, table_name, column_name, data_type, is_nullable, udt_name
		FROM information_schema.columns
		WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
		ORDER BY table_schema ASC, table_name ASC, ordinal_position ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query postgresql columns: %w", err)
	}
	for columnRows.Next() {
		var schemaName, rawTableName, columnName, dataType, nullable, udtName string
		if err := columnRows.Scan(&schemaName, &rawTableName, &columnName, &dataType, &nullable, &udtName); err != nil {
			columnRows.Close()
			return nil, fmt.Errorf("scan postgresql column: %w", err)
		}
		table := tableMap[schemaName+"."+rawTableName]
		if table == nil {
			continue
		}
		if dataType == "USER-DEFINED" && udtName != "" {
			dataType = udtName
		}
		table.Columns = append(table.Columns, domain.SourceColumn{Name: columnName, DataType: dataType, Nullable: strings.EqualFold(nullable, "YES")})
	}
	if err := columnRows.Err(); err != nil {
		columnRows.Close()
		return nil, fmt.Errorf("iterate postgresql columns: %w", err)
	}
	columnRows.Close()

	pkRows, err := db.QueryContext(ctx, `
		SELECT tc.table_schema, tc.table_name, kcu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON tc.constraint_name = kcu.constraint_name
		 AND tc.table_schema = kcu.table_schema
		 AND tc.table_name = kcu.table_name
		WHERE tc.table_schema NOT IN ('pg_catalog', 'information_schema') AND tc.constraint_type = 'PRIMARY KEY'
		ORDER BY tc.table_schema ASC, tc.table_name ASC, kcu.ordinal_position ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query postgresql primary keys: %w", err)
	}
	pkMap := map[string][]string{}
	for pkRows.Next() {
		var schemaName, rawTableName, columnName string
		if err := pkRows.Scan(&schemaName, &rawTableName, &columnName); err != nil {
			pkRows.Close()
			return nil, fmt.Errorf("scan postgresql primary key: %w", err)
		}
		pkMap[schemaName+"."+rawTableName] = append(pkMap[schemaName+"."+rawTableName], columnName)
	}
	if err := pkRows.Err(); err != nil {
		pkRows.Close()
		return nil, fmt.Errorf("iterate postgresql primary keys: %w", err)
	}
	pkRows.Close()

	for tableName, columns := range pkMap {
		if table := tableMap[tableName]; table != nil {
			table.PrimaryKey = strings.Join(columns, ",")
			for i := range table.Columns {
				for _, column := range columns {
					if table.Columns[i].Name == column {
						table.Columns[i].IsPrimaryKey = true
					}
				}
			}
		}
	}

	for _, tableName := range order {
		table := tableMap[tableName]
		if table == nil {
			continue
		}
		schemaName, rawTableName := splitPostgreSQLTableName(tableName)
		indexes, err := p.discoverIndexes(ctx, db, schemaName, rawTableName)
		if err != nil {
			return nil, err
		}
		table.Indexes = indexes
	}
	return finalizeDiscoveredTables(order, tableMap, pkMap), nil
}

func (p postgreSQLSourceProbe) discoverIndexes(ctx context.Context, db *sql.DB, schemaName, tableName string) ([]domain.SourceIndex, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT indexname, indexdef
		FROM pg_indexes
		WHERE schemaname = $1 AND tablename = $2
		ORDER BY indexname ASC
	`, schemaName, tableName)
	if err != nil {
		return nil, fmt.Errorf("query postgresql indexes for %s: %w", tableName, err)
	}
	defer rows.Close()
	var indexes []domain.SourceIndex
	for rows.Next() {
		var name, definition string
		if err := rows.Scan(&name, &definition); err != nil {
			return nil, fmt.Errorf("scan postgresql index for %s: %w", tableName, err)
		}
		upper := strings.ToUpper(definition)
		unique := strings.Contains(upper, "CREATE UNIQUE INDEX")
		indexType := "BTREE"
		if marker := strings.Index(upper, " USING "); marker >= 0 {
			tail := strings.TrimSpace(definition[marker+7:])
			if space := strings.IndexAny(tail, " ("); space > 0 {
				indexType = strings.ToUpper(tail[:space])
			}
		}
		columns := []string{}
		if open := strings.LastIndex(definition, "("); open >= 0 {
			if close := strings.LastIndex(definition, ")"); close > open {
				for _, raw := range strings.Split(definition[open+1:close], ",") {
					column := strings.Trim(strings.TrimSpace(raw), `"`)
					if column != "" && regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$]*$`).MatchString(column) {
						columns = append(columns, column)
					}
				}
			}
		}
		indexes = append(indexes, domain.SourceIndex{Name: name, Type: indexType, Columns: columns, Unique: unique})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate postgresql indexes for %s: %w", tableName, err)
	}
	return indexes, nil
}

func splitPostgreSQLTableName(value string) (string, string) {
	parts := strings.SplitN(value, ".", 2)
	if len(parts) != 2 {
		return "public", value
	}
	return parts[0], parts[1]
}
