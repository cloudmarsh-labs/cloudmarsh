package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/migrator"
	"gorm.io/gorm/schema"

	"lakehouse-platform/backend/internal/domain"
)

// The small in-memory GORM adapter is only for service entrypoint tests. The
// production store methods still build their statements; this adapter handles
// the job and source reads and writes used by these test paths.
type managedPreviewTestMemoryStore struct {
	mu               sync.Mutex
	jobs             map[string]domain.SyncJob
	sources          map[string]domain.SourceInstance
	tables           []domain.SourceTable
	runtimeTemplates []domain.RuntimeTemplate
}

var (
	managedPreviewTestMemoryStores   = make(map[*managedPreviewTestMemoryGormStore]*managedPreviewTestMemoryStore)
	managedPreviewTestMemoryStoresMu sync.Mutex
	managedPreviewTestMemoryPluginMu sync.Mutex
)

func newArtifactPreviewMemoryRepository(t *testing.T, data *managedPreviewTestMemoryStore) (*gorm.DB, *managedPreviewTestMemoryGormStore) {
	t.Helper()
	managedPreviewTestMemoryPluginMu.Lock()
	defer managedPreviewTestMemoryPluginMu.Unlock()
	executor := &managedPreviewTestMemoryGormStore{}
	dialector := &managedPreviewTestMemoryDialector{executor: executor}
	db, err := gorm.Open(dialector, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), SkipDefaultTransaction: true})
	if err != nil {
		t.Fatalf("open in-memory repository: %v", err)
	}
	if err := db.Use(managedPreviewTestMemoryPluginFunc(func(db *gorm.DB) {
		db.Callback().Query().Replace("gorm:query", func(db *gorm.DB) {
			if db.Error == nil {
				managedPreviewTestMemoryQuery(db, executor)
			}
		})
		db.Callback().Row().Replace("gorm:row", func(db *gorm.DB) {
			if db.Error == nil {
				managedPreviewTestMemoryQuery(db, executor)
			}
		})
		db.Callback().Create().Replace("gorm:create", func(db *gorm.DB) {
			if db.Error == nil {
				managedPreviewTestMemoryWrite(db, executor, true)
			}
		})
		db.Callback().Update().Replace("gorm:update", func(db *gorm.DB) {
			if db.Error == nil {
				managedPreviewTestMemoryWrite(db, executor, false)
			}
		})
		db.Callback().Create().Replace("gorm:commit_or_rollback_transaction", func(*gorm.DB) {})
		db.Callback().Update().Replace("gorm:commit_or_rollback_transaction", func(*gorm.DB) {})
	})); err != nil {
		t.Fatalf("install memory repository callbacks: %v", err)
	}
	owner := &managedPreviewTestMemoryOwner{data: data}
	if session, ok := db.ConnPool.(*managedPreviewTestMemorySession); ok {
		session.owner = owner
	}
	managedPreviewTestMemoryStoresMu.Lock()
	managedPreviewTestMemoryStores[executor] = data
	managedPreviewTestMemoryStoresMu.Unlock()
	t.Cleanup(func() {
		t.Helper()
		managedPreviewTestMemoryPluginMu.Lock()
		defer managedPreviewTestMemoryPluginMu.Unlock()
		managedPreviewTestMemoryStoresMu.Lock()
		delete(managedPreviewTestMemoryStores, executor)
		managedPreviewTestMemoryStoresMu.Unlock()
	})
	return db, executor
}

type managedPreviewTestMemoryPluginFunc func(*gorm.DB)

func (f managedPreviewTestMemoryPluginFunc) Name() string                 { return "artifact_preview_memory_test" }
func (f managedPreviewTestMemoryPluginFunc) Initialize(db *gorm.DB) error { f(db); return nil }

type managedPreviewTestMemoryOwner struct {
	data *managedPreviewTestMemoryStore
}

type managedPreviewTestMemorySession struct {
	managedPreviewTestMemoryGormStore
	owner *managedPreviewTestMemoryOwner
}

type managedPreviewTestMemoryDialector struct {
	executor *managedPreviewTestMemoryGormStore
}

func (*managedPreviewTestMemoryDialector) Name() string { return "postgres" }
func (d *managedPreviewTestMemoryDialector) Initialize(db *gorm.DB) error {
	db.ConnPool = &managedPreviewTestMemorySession{managedPreviewTestMemoryGormStore: *d.executor}
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{
		CreateClauses: []string{"INSERT", "VALUES", "ON CONFLICT"},
		UpdateClauses: []string{"UPDATE", "SET", "WHERE"},
		DeleteClauses: []string{"DELETE", "WHERE"},
		QueryClauses:  []string{"SELECT", "FROM", "WHERE", "ORDER BY", "LIMIT"},
	})
	return nil
}
func (d *managedPreviewTestMemoryDialector) Migrator(db *gorm.DB) gorm.Migrator {
	return migrator.Migrator{Config: migrator.Config{DB: db, Dialector: d}}
}
func (*managedPreviewTestMemoryDialector) DataTypeOf(*schema.Field) string { return "text" }
func (*managedPreviewTestMemoryDialector) DefaultValueOf(*schema.Field) clause.Expression {
	return clause.Expr{SQL: "DEFAULT"}
}
func (*managedPreviewTestMemoryDialector) BindVarTo(writer clause.Writer, statement *gorm.Statement, _ interface{}) {
	writer.WriteByte('$')
	writer.WriteString(strconv.Itoa(len(statement.Vars)))
}
func (*managedPreviewTestMemoryDialector) QuoteTo(writer clause.Writer, value string) {
	writer.WriteByte('"')
	writer.WriteString(strings.ReplaceAll(value, `"`, `""`))
	writer.WriteByte('"')
}
func (*managedPreviewTestMemoryDialector) Explain(sql string, vars ...interface{}) string {
	return logger.ExplainSQL(sql, nil, `'`, vars...)
}

type managedPreviewTestMemoryGormStore struct{}

func (*managedPreviewTestMemoryGormStore) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errors.New("memory repository does not prepare SQL")
}
func (*managedPreviewTestMemoryGormStore) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	db := sql.OpenDB(managedPreviewTestMemoryEmptyConnector{})
	defer db.Close()
	return db.QueryRow("SELECT 1")
}
func (*managedPreviewTestMemoryGormStore) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, errors.New("memory repository does not execute SQL")
}
func (*managedPreviewTestMemoryGormStore) ExecContext(context.Context, string, ...interface{}) (sql.Result, error) {
	return managedPreviewTestMemoryResult{RowsAffectedChanged: false}, nil
}
func (executor *managedPreviewTestMemoryGormStore) BeginTx(context.Context, *sql.TxOptions) (gorm.ConnPool, error) {
	return &managedPreviewTestMemoryTx{inner: executor}, nil
}

type managedPreviewTestMemoryTx struct {
	inner *managedPreviewTestMemoryGormStore
}

func (*managedPreviewTestMemoryTx) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errors.New("memory repository does not prepare SQL")
}
func (*managedPreviewTestMemoryTx) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return &sql.Row{}
}
func (*managedPreviewTestMemoryTx) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, errors.New("memory repository does not execute SQL")
}
func (tx *managedPreviewTestMemoryTx) ExecContext(ctx context.Context, sql string, values ...interface{}) (sql.Result, error) {
	return tx.inner.ExecContext(ctx, sql, values...)
}
func (*managedPreviewTestMemoryTx) Commit() error   { return nil }
func (*managedPreviewTestMemoryTx) Rollback() error { return nil }

type managedPreviewTestMemoryResult struct{ RowsAffectedChanged bool }

func (r managedPreviewTestMemoryResult) LastInsertId() (int64, error) { return 0, nil }
func (r managedPreviewTestMemoryResult) RowsAffected() (int64, error) {
	if r.RowsAffectedChanged {
		return 1, nil
	}
	return 0, nil
}

type managedPreviewTestMemoryEmptyConnector struct{}

func (managedPreviewTestMemoryEmptyConnector) Connect(context.Context) (driver.Conn, error) {
	return managedPreviewTestMemoryEmptyConn{}, nil
}
func (managedPreviewTestMemoryEmptyConnector) Driver() driver.Driver {
	return managedPreviewTestMemoryEmptyDriver{}
}

type managedPreviewTestMemoryEmptyDriver struct{}

func (managedPreviewTestMemoryEmptyDriver) Open(string) (driver.Conn, error) {
	return managedPreviewTestMemoryEmptyConn{}, nil
}

type managedPreviewTestMemoryEmptyConn struct{}

func (managedPreviewTestMemoryEmptyConn) Prepare(string) (driver.Stmt, error) {
	return nil, driver.ErrSkip
}
func (managedPreviewTestMemoryEmptyConn) Close() error              { return nil }
func (managedPreviewTestMemoryEmptyConn) Begin() (driver.Tx, error) { return nil, driver.ErrSkip }
func (managedPreviewTestMemoryEmptyConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return managedPreviewTestMemoryEmptyRows{}, nil
}

type managedPreviewTestMemoryEmptyRows struct{}

func (managedPreviewTestMemoryEmptyRows) Columns() []string         { return []string{"value"} }
func (managedPreviewTestMemoryEmptyRows) Close() error              { return nil }
func (managedPreviewTestMemoryEmptyRows) Next([]driver.Value) error { return errors.New("not found") }

func (data *managedPreviewTestMemoryStore) copyJob(job domain.SyncJob) domain.SyncJob {
	result := job
	if job.CDCYAMLConfig != nil {
		config := *job.CDCYAMLConfig
		result.CDCYAMLConfig = &config
	}
	return result
}

func (data *managedPreviewTestMemoryStore) saveJob(job domain.SyncJob) {
	data.mu.Lock()
	defer data.mu.Unlock()
	data.jobs[job.ID] = data.copyJob(job)
}

func (data *managedPreviewTestMemoryStore) job(id string) domain.SyncJob {
	data.mu.Lock()
	defer data.mu.Unlock()
	return data.copyJob(data.jobs[id])
}

func (data *managedPreviewTestMemoryStore) jobIDs() []string {
	data.mu.Lock()
	defer data.mu.Unlock()
	ids := make([]string, 0, len(data.jobs))
	for id := range data.jobs {
		ids = append(ids, id)
	}
	return ids
}

func managedPreviewTestMemoryStoreFor(executor *managedPreviewTestMemoryGormStore) *managedPreviewTestMemoryStore {
	managedPreviewTestMemoryStoresMu.Lock()
	defer managedPreviewTestMemoryStoresMu.Unlock()
	return managedPreviewTestMemoryStores[executor]
}

func managedPreviewTestMemoryWrite(db *gorm.DB, executor *managedPreviewTestMemoryGormStore, create bool) {
	data := managedPreviewTestMemoryStoreFor(executor)
	if owner, ok := db.Statement.ConnPool.(*managedPreviewTestMemorySession); ok {
		data = owner.owner.data
	}
	_ = executor
	if data == nil {
		db.AddError(errors.New("memory store was not initialized"))
		return
	}
	value := reflect.Indirect(reflect.ValueOf(db.Statement.Dest))
	if value.IsValid() && value.Kind() == reflect.Ptr {
		value = reflect.Indirect(value)
	}
	if value.IsValid() && db.Statement.Schema != nil && db.Statement.Schema.Table == "sync_jobs" {
		updated, ok := db.Statement.Dest.(*domain.SyncJob)
		if !ok {
			return
		}
		data.saveJob(*updated)
		db.RowsAffected = 1
		return
	}
	if value.IsValid() && value.Kind() == reflect.Slice {
		for index := 0; index < value.Len(); index++ {
			element := value.Index(index)
			if element.Kind() == reflect.Ptr {
				element = reflect.Indirect(element)
			}
			if row, ok := element.Interface().(domain.SourceTable); ok {
				data.mu.Lock()
				data.tables = append(data.tables, row)
				data.mu.Unlock()
			}
		}
		db.RowsAffected = int64(value.Len())
		return
	}
	if value.IsValid() {
		switch row := value.Interface().(type) {
		case domain.SyncJob:
			data.saveJob(row)
			db.RowsAffected = 1
			return
		case domain.RuntimeTemplate:
			data.mu.Lock()
			if create {
				data.runtimeTemplates = append(data.runtimeTemplates, row)
			} else {
				for index := range data.runtimeTemplates {
					if data.runtimeTemplates[index].ID == row.ID {
						data.runtimeTemplates[index] = row
					}
				}
			}
			data.mu.Unlock()
			db.RowsAffected = 1
			return
		case domain.SourceInstance:
			data.mu.Lock()
			data.sources[row.ID] = row
			data.mu.Unlock()
			db.RowsAffected = 1
			return
		}
	}
	if create {
		db.AddError(fmt.Errorf("unsupported memory create type %T", db.Statement.Dest))
		return
	}
	db.RowsAffected = 1
	db.RowsAffected = 1
}

func managedPreviewTestMemoryQueryRuntimeTemplate(db *gorm.DB, data *managedPreviewTestMemoryStore, destination *domain.RuntimeTemplate) bool {
	data.mu.Lock()
	defer data.mu.Unlock()
	var templates []domain.RuntimeTemplate
	for _, template := range data.runtimeTemplates {
		typeMatches := false
		for _, candidate := range db.Statement.Vars {
			if candidate == string(template.Type) || candidate == template.Type {
				typeMatches = true
				break
			}
		}
		if typeMatches && template.Enabled && template.IsDefault {
			templates = append(templates, template)
		}
	}
	if len(templates) == 0 {
		db.AddError(gorm.ErrRecordNotFound)
		return true
	}
	*destination = templates[len(templates)-1]
	db.RowsAffected = 1
	return true
}

func managedPreviewTestMemoryQuery(db *gorm.DB, executor *managedPreviewTestMemoryGormStore) {
	data := managedPreviewTestMemoryStoreFor(executor)
	if owner, ok := db.Statement.ConnPool.(*managedPreviewTestMemorySession); ok {
		data = owner.owner.data
	}
	if data == nil {
		db.AddError(errors.New("memory store was not initialized"))
		return
	}
	callbacks.BuildQuerySQL(db)
	if db.Error != nil {
		return
	}
	if db.Statement.Dest == nil {
		return
	}
	query := db.Statement.SQL.String()
	destination := db.Statement.Dest
	if template, ok := destination.(*domain.RuntimeTemplate); ok {
		if managedPreviewTestMemoryQueryRuntimeTemplate(db, data, template) {
			return
		}
	}
	switch destination := destination.(type) {
	case *domain.SyncJob:
		data.mu.Lock()
		jobs := make([]domain.SyncJob, 0, len(data.jobs))
		for _, job := range data.jobs {
			jobs = append(jobs, data.copyJob(job))
		}
		data.mu.Unlock()
		if len(jobs) == 0 {
			db.AddError(gorm.ErrRecordNotFound)
			return
		}
		for _, job := range jobs {
			if len(data.jobs) == 1 {
				*destination = job
				db.RowsAffected = 1
				return
			}
		}
		*destination = jobs[0]
		db.RowsAffected = 1
		return
	case *[]*domain.CDCYAMLJobConfig:
		*destination = nil
		db.RowsAffected = 1
		return
	case *[]domain.LineageNodeRecord:
		for _, table := range data.tables {
			*destination = append(*destination, domain.LineageNodeRecord{
				ID:       "lineage-" + table.SourceID + "-" + table.ID,
				TenantID: table.TenantID, ResourceScope: table.ResourceScope,
				Label: table.TableName, FullName: table.DatabaseName + "." + table.TableName,
				Catalog: "lakehouse", Database: table.DatabaseName, Table: table.TableName,
				SourceID: table.SourceID, Kind: "source", UpdatedAt: time.Now().UTC(),
			})
		}
		db.RowsAffected = int64(len(*destination))
		return
	case *[]domain.RuntimeTemplate:
		data.mu.Lock()
		*destination = append([]domain.RuntimeTemplate(nil), data.runtimeTemplates...)
		data.mu.Unlock()
		db.RowsAffected = int64(len(*destination))
		return

	case *[]domain.SourceTable:
		data.mu.Lock()
		*destination = append([]domain.SourceTable(nil), data.tables...)
		data.mu.Unlock()
		db.RowsAffected = int64(len(*destination))
		return
	case *domain.SourceInstance:
		data.mu.Lock()
		for _, source := range data.sources {
			if stringValueInStatementValues(source.ID, db.Statement.Vars) {
				*destination = source
				db.RowsAffected = 1
				break
			}
		}
		if db.RowsAffected == 0 && len(data.sources) == 1 {
			for _, source := range data.sources {
				*destination = source
				db.RowsAffected = 1
			}
		}
		data.mu.Unlock()
		if db.RowsAffected == 0 {
			db.AddError(gorm.ErrRecordNotFound)
		}
		return
	case *domain.SourceTable:
		data.mu.Lock()
		for _, table := range data.tables {
			if stringValueInStatementValues(table.ID, db.Statement.Vars) {
				*destination = table
				db.RowsAffected = 1
				break
			}
		}
		if db.RowsAffected == 0 && len(data.tables) == 1 {
			*destination = data.tables[0]
			db.RowsAffected = 1
		}
		data.mu.Unlock()
		if db.RowsAffected == 0 {
			db.AddError(gorm.ErrRecordNotFound)
		}
		return
	}
	db.AddError(fmt.Errorf("unsupported memory query destination %T: %s", destination, query))
}

func stringValueInStatementValues(value string, values []interface{}) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
