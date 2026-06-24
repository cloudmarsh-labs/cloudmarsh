package database

import (
	"database/sql"
	"fmt"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func Connect(cfg config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DatabaseDSN), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("open sql db: %w", err)
	}
	if err := ping(sqlDB); err != nil {
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return db, nil
}

func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&domain.AppUser{},
		&domain.Tenant{},
		&domain.UserTenantMembership{},
		&domain.SourceInstance{},
		&domain.SourceTable{},
		&domain.ExcelSheetData{},
		&domain.SyncJob{},
		&domain.CDCYAMLJobConfig{},
		&domain.CDCServerIDAllocation{},
		&domain.JobRun{},
		&domain.JobRunEvent{},
		&domain.JobRelease{},
		&domain.LineageNodeRecord{},
		&domain.LineageEdgeRecord{},
		&domain.LineageJobBuildRecord{},
		&domain.DAGWorkflow{},
		&domain.DAGNode{},
		&domain.DAGEdge{},
		&domain.DAGRun{},
		&domain.DAGNodeRun{},
		&domain.RuntimeTemplate{},
		&domain.AIConversation{},
		&domain.AIMessage{},
		&domain.AIToolCall{},
		&domain.AIActionAudit{},
		&domain.OperationAudit{},
	); err != nil {
		return err
	}

	if err := migrateLegacySourceCredentials(db); err != nil {
		return err
	}
	if err := migrateSourceConnectionMetadata(db); err != nil {
		return err
	}
	if err := backfillMultiTenantDefaults(db); err != nil {
		return err
	}
	return nil
}

func ping(db *sql.DB) error {
	return db.Ping()
}

func migrateLegacySourceCredentials(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE source_instances DROP COLUMN IF EXISTS secret_ref;`,
	}

	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("run legacy migration %q: %w", statement, err)
		}
	}

	return nil
}

func migrateSourceConnectionMetadata(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE source_instances ALTER COLUMN host TYPE text;`,
		`ALTER TABLE source_instances ADD COLUMN IF NOT EXISTS connection_options text;`,
	}

	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("run source connection metadata migration %q: %w", statement, err)
		}
	}

	return nil
}

func backfillMultiTenantDefaults(db *gorm.DB) error {
	statements := []string{
		fmt.Sprintf(
			`INSERT INTO tenants (id, code, name, description, built_in, created_at, updated_at)
			 VALUES ('%s', 'platform', '平台空间', '平台内部资源默认归属空间', true, NOW(), NOW())
			 ON CONFLICT (id) DO UPDATE SET code = EXCLUDED.code, name = EXCLUDED.name, description = EXCLUDED.description, built_in = EXCLUDED.built_in, updated_at = NOW();`,
			domain.PlatformTenantID,
		),
		`UPDATE app_users SET global_role = COALESCE(NULLIF(global_role, ''), 'user');`,
		fmt.Sprintf(`UPDATE source_instances SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal'), created_by = COALESCE(created_by, '');`, domain.PlatformTenantID),
		fmt.Sprintf(`UPDATE source_tables SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal'), created_by = COALESCE(created_by, '');`, domain.PlatformTenantID),
		fmt.Sprintf(`UPDATE sync_jobs SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal'), created_by = COALESCE(created_by, '');`, domain.PlatformTenantID),
		fmt.Sprintf(`UPDATE sync_jobs SET target_source_id = COALESCE(NULLIF(target_source_id, ''), '%s'), source_catalog = COALESCE(source_catalog, ''), source_database = COALESCE(source_database, ''), source_table = COALESCE(source_table, '');`, domain.LakehouseSourceID),
		fmt.Sprintf(`UPDATE job_runs SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal');`, domain.PlatformTenantID),
		fmt.Sprintf(`UPDATE job_releases SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal'), created_by = COALESCE(created_by, '');`, domain.PlatformTenantID),
	}

	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("run multi-tenant migration %q: %w", statement, err)
		}
	}

	return nil
}
