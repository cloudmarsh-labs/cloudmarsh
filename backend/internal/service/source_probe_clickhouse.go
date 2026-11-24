package service

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	clickhouse "github.com/ClickHouse/clickhouse-go/v2"

	"lakehouse-platform/backend/internal/domain"
)

func (p clickHouseSourceProbe) Ping(ctx context.Context) error {
	return p.withDB(ctx, func(*sql.DB) error {
		return nil
	})
}

func (p clickHouseSourceProbe) DiscoverDatabases(ctx context.Context) ([]string, error) {
	var databases []string
	queryCtx := clickHouseProbeContext(ctx)
	err := p.withDB(ctx, func(db *sql.DB) error {
		rows, err := db.QueryContext(queryCtx, fmt.Sprintf(`
				SELECT name
				FROM %s
				WHERE name NOT IN ('INFORMATION_SCHEMA', 'information_schema', 'system')
				GROUP BY name
				ORDER BY name ASC
			`, clickHouseSourceProbeSystemTable(p.source, "databases")))
		if err != nil {
			return fmt.Errorf("query clickhouse databases: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var databaseName string
			if err := rows.Scan(&databaseName); err != nil {
				return fmt.Errorf("scan clickhouse database: %w", err)
			}
			databases = append(databases, databaseName)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate clickhouse databases: %w", err)
		}
		return nil
	})
	return databases, err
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
		tableRows, err := db.QueryContext(queryCtx, fmt.Sprintf(`
				SELECT name, primary_key, sorting_key
				FROM %s
				WHERE database = ? AND is_temporary = 0
				GROUP BY name, primary_key, sorting_key
				ORDER BY name ASC
			`, clickHouseSourceProbeSystemTable(p.source, "tables")), p.source.DatabaseName)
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
				ID:               stableTableIDForDatabase(p.source.ID, p.defaultDatabaseName, p.source.DatabaseName, tableName),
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

		columnRows, hasColumnComment, err := queryClickHouseColumns(queryCtx, db, p.source, p.source.DatabaseName)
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

		skippingIndexRows, err := db.QueryContext(queryCtx, fmt.Sprintf(`
				SELECT table, name, type, expr
				FROM %s
				WHERE database = ?
				GROUP BY table, name, type, expr
				ORDER BY table ASC, name ASC
			`, clickHouseSourceProbeSystemTable(p.source, "data_skipping_indices")), p.source.DatabaseName)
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

func queryClickHouseColumns(ctx context.Context, db *sql.DB, source domain.SourceInstance, database string) (*sql.Rows, bool, error) {
	columnsTable := clickHouseSourceProbeSystemTable(source, "columns")
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`
		SELECT table, name, type, is_in_primary_key, any(comment) AS comment
		FROM %s
		WHERE database = ?
		GROUP BY table, name, type, is_in_primary_key
		ORDER BY table ASC, min(position) ASC
	`, columnsTable), database)
	if err == nil {
		return rows, true, nil
	}
	if !isIgnorableClickHouseColumnCommentError(err) {
		return nil, false, err
	}

	rows, fallbackErr := db.QueryContext(ctx, fmt.Sprintf(`
		SELECT table, name, type, is_in_primary_key
		FROM %s
		WHERE database = ?
		GROUP BY table, name, type, is_in_primary_key
		ORDER BY table ASC, min(position) ASC
	`, columnsTable), database)
	return rows, false, fallbackErr
}

func clickHouseSourceProbeSystemTable(source domain.SourceInstance, table string) string {
	table = strings.TrimSpace(table)
	switch table {
	case "databases", "tables", "columns", "data_skipping_indices":
	default:
		panic(fmt.Sprintf("unsupported ClickHouse system table: %s", table))
	}
	if source.ResourceScope == domain.ResourceScopePlatformInternal {
		return fmt.Sprintf("clusterAllReplicas('{cluster}', system.%s)", table)
	}
	return "system." + table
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
	dialTimeout, readTimeout, err := clickHouseTimeoutsForSource(p.source, 5*time.Second, 20*time.Second)
	if err != nil {
		return nil, err
	}
	options := &clickhouse.Options{
		Addr: []string{fmt.Sprintf("%s:%d", p.source.Host, p.source.Port)},
		Auth: clickhouse.Auth{
			Database: p.source.DatabaseName,
			Username: p.source.Username,
			Password: p.source.Password,
		},
		Protocol:    protocol,
		DialTimeout: dialTimeout,
		ReadTimeout: readTimeout,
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
	case domain.ClickHouseProtocolHTTPS:
		return []clickhouse.Protocol{clickhouse.HTTP}
	case domain.ClickHouseProtocolNative:
		return []clickhouse.Protocol{clickhouse.Native}
	default:
		// HTTP is the platform default. Do not infer Native from port 9000: a
		// missing protocol must never silently cross the HTTP/TCP boundary.
		return []clickhouse.Protocol{clickhouse.HTTP}
	}
}

func (p clickHouseSourceProbe) tlsConfig(protocol clickhouse.Protocol) *tls.Config {
	if (protocol == clickhouse.HTTP && (p.source.Port == 8443 || strings.EqualFold(strings.TrimSpace(p.source.Protocol), string(domain.ClickHouseProtocolHTTPS)))) || (protocol == clickhouse.Native && p.source.Port == 9440) {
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

func clickHouseTypeNullable(dataType string) bool {
	normalized := strings.ReplaceAll(strings.ToLower(dataType), " ", "")
	return strings.Contains(normalized, "nullable(")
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
