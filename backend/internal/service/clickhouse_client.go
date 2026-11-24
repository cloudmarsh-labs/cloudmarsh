package service

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	clickhouse "github.com/ClickHouse/clickhouse-go/v2"

	"lakehouse-platform/backend/internal/domain"
)

type clickHouseSQLClient struct {
	source          domain.SourceInstance
	database        string
	dialTimeout     time.Duration
	readTimeout     time.Duration
	optionsErr      error
	maxOpenConns    int
	maxIdleConns    int
	connMaxLifetime time.Duration
}

func newClickHouseSQLClient(source domain.SourceInstance, database string) clickHouseSQLClient {
	database = strings.TrimSpace(database)
	if database == "" {
		database = strings.TrimSpace(source.DatabaseName)
	}
	client := clickHouseSQLClient{
		source:          source,
		database:        database,
		dialTimeout:     5 * time.Second,
		readTimeout:     20 * time.Second,
		maxOpenConns:    1,
		maxIdleConns:    1,
		connMaxLifetime: time.Minute,
	}
	dialTimeout, readTimeout, err := clickHouseTimeoutsForSource(source, client.dialTimeout, client.readTimeout)
	if err != nil {
		client.optionsErr = err
		return client
	}
	client.dialTimeout = dialTimeout
	client.readTimeout = readTimeout
	return client
}

func (c clickHouseSQLClient) Ping(ctx context.Context) error {
	return c.WithDB(ctx, func(context.Context, *sql.DB) error {
		return nil
	})
}

func (c clickHouseSQLClient) Query(ctx context.Context, query string, fn func(*sql.Rows) error, args ...any) error {
	if fn == nil {
		return errors.New("clickhouse query callback is required")
	}
	return c.WithDB(ctx, func(queryCtx context.Context, db *sql.DB) error {
		rows, err := db.QueryContext(queryCtx, query, args...)
		if err != nil {
			return fmt.Errorf("query clickhouse: %w", err)
		}
		defer rows.Close()

		if err := fn(rows); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate clickhouse rows: %w", err)
		}
		return nil
	})
}

func (c clickHouseSQLClient) QueryRow(ctx context.Context, query string, fn func(*sql.Row) error, args ...any) error {
	if fn == nil {
		return errors.New("clickhouse row callback is required")
	}
	return c.WithDB(ctx, func(queryCtx context.Context, db *sql.DB) error {
		if err := fn(db.QueryRowContext(queryCtx, query, args...)); err != nil {
			return fmt.Errorf("query clickhouse row: %w", err)
		}
		return nil
	})
}

func (c clickHouseSQLClient) Exec(ctx context.Context, statements ...string) error {
	executable := splitClickHouseSQLStatements(statements...)
	if len(executable) == 0 {
		return nil
	}
	return c.WithDB(ctx, func(queryCtx context.Context, db *sql.DB) error {
		for _, statement := range executable {
			if _, err := db.ExecContext(queryCtx, statement); err != nil {
				return fmt.Errorf("exec clickhouse statement: %w", err)
			}
		}
		return nil
	})
}

func (c clickHouseSQLClient) WithDB(ctx context.Context, fn func(context.Context, *sql.DB) error) error {
	if fn == nil {
		return errors.New("clickhouse db callback is required")
	}
	if c.optionsErr != nil {
		return c.optionsErr
	}

	queryCtx := clickHouseProbeContext(ctx)
	var lastErr error
	for _, protocol := range clickHouseProtocolCandidatesForSource(c.source) {
		db, err := c.open(protocol)
		if err != nil {
			lastErr = err
			continue
		}

		if err := db.PingContext(queryCtx); err != nil {
			_ = db.Close()
			lastErr = err
			continue
		}

		err = fn(queryCtx, db)
		_ = db.Close()
		if err != nil {
			return err
		}
		return nil
	}

	return wrapClickHouseConnectionError(lastErr)
}

func (c clickHouseSQLClient) open(protocol clickhouse.Protocol) (*sql.DB, error) {
	options := &clickhouse.Options{
		Addr: []string{fmt.Sprintf("%s:%d", c.source.Host, c.source.Port)},
		Auth: clickhouse.Auth{
			Database: c.database,
			Username: c.source.Username,
			Password: c.source.Password,
		},
		Protocol:    protocol,
		DialTimeout: c.dialTimeout,
		ReadTimeout: c.readTimeout,
	}
	if tlsConfig := clickHouseTLSConfigForSource(c.source, protocol); tlsConfig != nil {
		options.TLS = tlsConfig
	}

	db := clickhouse.OpenDB(options)
	configureClickHouseSQLPool(db, c.maxOpenConns, c.maxIdleConns, c.connMaxLifetime)
	return db, nil
}

func clickHouseProtocolCandidatesForSource(source domain.SourceInstance) []clickhouse.Protocol {
	switch domain.ClickHouseProtocol(strings.ToLower(strings.TrimSpace(source.Protocol))) {
	case domain.ClickHouseProtocolHTTP:
		return []clickhouse.Protocol{clickhouse.HTTP}
	case domain.ClickHouseProtocolHTTPS:
		return []clickhouse.Protocol{clickhouse.HTTP}
	case domain.ClickHouseProtocolNative:
		return []clickhouse.Protocol{clickhouse.Native}
	default:
		// HTTP is the platform default. Keep Native (9000/9440) opt-in so a
		// legacy row with an empty protocol cannot use the wrong interface.
		return []clickhouse.Protocol{clickhouse.HTTP}
	}
}

func clickHouseTLSConfigForSource(source domain.SourceInstance, protocol clickhouse.Protocol) *tls.Config {
	if (protocol == clickhouse.HTTP && (source.Port == 8443 || strings.EqualFold(strings.TrimSpace(source.Protocol), string(domain.ClickHouseProtocolHTTPS)))) || (protocol == clickhouse.Native && source.Port == 9440) {
		return &tls.Config{}
	}
	return nil
}

func configureClickHouseSQLPool(db *sql.DB, maxOpenConns, maxIdleConns int, connMaxLifetime time.Duration) {
	if db == nil {
		return
	}
	if maxOpenConns <= 0 {
		maxOpenConns = 1
	}
	if maxIdleConns <= 0 {
		maxIdleConns = 1
	}
	if connMaxLifetime <= 0 {
		connMaxLifetime = time.Minute
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxIdleConns)
	db.SetConnMaxLifetime(connMaxLifetime)
}

func wrapClickHouseConnectionError(err error) error {
	if err != nil && strings.Contains(err.Error(), "unexpected packet [72]") {
		return fmt.Errorf("clickhouse 握手失败，当前端口更像 HTTP 端口，请确认填写 8123/8443（HTTP）还是 9000/9440（native）: %w", err)
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("open clickhouse connection: no available protocol")
}

func splitClickHouseSQLStatements(chunks ...string) []string {
	statements := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		statements = append(statements, splitClickHouseSQLChunk(chunk)...)
	}
	return statements
}

func splitClickHouseSQLChunk(sqlText string) []string {
	statements := make([]string, 0)
	var builder strings.Builder

	var quote rune
	lineComment := false
	blockComment := false
	runes := []rune(sqlText)

	appendStatement := func() {
		statement := strings.TrimSpace(builder.String())
		builder.Reset()
		if statement == "" || isCommentOnlyClickHouseStatement(statement) {
			return
		}
		statements = append(statements, statement)
	}

	for index := 0; index < len(runes); index++ {
		current := runes[index]
		next := rune(0)
		if index+1 < len(runes) {
			next = runes[index+1]
		}

		if lineComment {
			builder.WriteRune(current)
			if current == '\n' {
				lineComment = false
			}
			continue
		}
		if blockComment {
			builder.WriteRune(current)
			if current == '*' && next == '/' {
				builder.WriteRune(next)
				index++
				blockComment = false
			}
			continue
		}
		if quote != 0 {
			builder.WriteRune(current)
			switch {
			case current == '\\' && index+1 < len(runes):
				builder.WriteRune(runes[index+1])
				index++
			case current == quote:
				if quote == '\'' && index+1 < len(runes) && runes[index+1] == '\'' {
					builder.WriteRune(runes[index+1])
					index++
					continue
				}
				quote = 0
			}
			continue
		}

		if current == '-' && next == '-' {
			builder.WriteRune(current)
			builder.WriteRune(next)
			index++
			lineComment = true
			continue
		}
		if current == '/' && next == '*' {
			builder.WriteRune(current)
			builder.WriteRune(next)
			index++
			blockComment = true
			continue
		}

		switch current {
		case '\'', '"', '`':
			quote = current
			builder.WriteRune(current)
		case ';':
			appendStatement()
		default:
			builder.WriteRune(current)
		}
	}

	appendStatement()
	return statements
}

func isCommentOnlyClickHouseStatement(statement string) bool {
	trimmed := strings.TrimSpace(statement)
	for trimmed != "" {
		switch {
		case strings.HasPrefix(trimmed, "--"):
			lineEnd := strings.IndexByte(trimmed, '\n')
			if lineEnd < 0 {
				return true
			}
			trimmed = strings.TrimSpace(trimmed[lineEnd+1:])
		case strings.HasPrefix(trimmed, "/*"):
			blockEnd := strings.Index(trimmed, "*/")
			if blockEnd < 0 {
				return true
			}
			trimmed = strings.TrimSpace(trimmed[blockEnd+2:])
		default:
			return false
		}
	}
	return true
}
