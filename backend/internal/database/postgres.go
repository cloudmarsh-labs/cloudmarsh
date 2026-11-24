package database

import (
	"database/sql"
	"fmt"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

const migrationAdvisoryLockKey int64 = 0x4c414b45484f5553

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
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", migrationAdvisoryLockKey).Error; err != nil {
			return fmt.Errorf("acquire postgres migration lock: %w", err)
		}
		return migrate(tx)
	})
}

func migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&domain.AppUser{},
		&domain.Tenant{},
		&domain.UserTenantMembership{},
		&domain.PermissionGroup{},
		&domain.UserPermissionGroup{},
		&domain.SourceInstance{},
		&domain.SourceTable{},
		&domain.ExcelSheetData{},
		&domain.SyncJob{},
		&domain.CDCYAMLJobConfig{},
		&domain.CDCServerIDAllocation{},
		&domain.JobAccelerationConfig{},
		&domain.JobAccelerationStatus{},
		&domain.JobRun{},
		&domain.JobRunEvent{},
		&domain.JobRuntimeLog{},
		&domain.JobRelease{},
		&domain.LineageNodeRecord{},
		&domain.LineageEdgeRecord{},
		&domain.LineageJobBuildRecord{},
		&domain.DAGWorkflow{},
		&domain.DAGNode{},
		&domain.DAGEdge{},
		&domain.DAGRun{},
		&domain.DAGNodeRun{},
		&domain.BackfillSensorRule{},
		&domain.BackfillSensorOffset{},
		&domain.BackfillSensorEvent{},
		&domain.BackfillSensorTriggerRun{},
		&domain.ManualBackfillBatch{},
		&domain.ManualBackfillInstance{},
		&domain.RuntimeTemplate{},
		&domain.AIConversation{},
		&domain.AIMessage{},
		&domain.AIToolCall{},
		&domain.ConsoleArtifact{},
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
	if err := migrateBackfillSensorIndexes(db); err != nil {
		return err
	}
	if err := migrateManualBackfillIndexes(db); err != nil {
		return err
	}
	if err := migrateJobAccelerationIndexes(db); err != nil {
		return err
	}
	return nil
}

func ping(db *sql.DB) error {
	return db.Ping()
}

func migrateLegacySourceCredentials(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE IF EXISTS source_instances DROP COLUMN IF EXISTS secret_ref;`,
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
		`ALTER TABLE IF EXISTS source_instances ALTER COLUMN host TYPE text;`,
		`ALTER TABLE IF EXISTS source_instances ADD COLUMN IF NOT EXISTS connection_options text;`,
		`ALTER TABLE IF EXISTS source_tables ALTER COLUMN primary_key TYPE text;`,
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
		fmt.Sprintf(`UPDATE sensor_rules SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal'), created_by = COALESCE(created_by, '');`, domain.PlatformTenantID),
		fmt.Sprintf(`UPDATE sensor_offsets SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal');`, domain.PlatformTenantID),
		fmt.Sprintf(`UPDATE sensor_events SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal');`, domain.PlatformTenantID),
		fmt.Sprintf(`UPDATE sensor_trigger_runs SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal');`, domain.PlatformTenantID),
	}

	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("run multi-tenant migration %q: %w", statement, err)
		}
	}

	return nil
}

func migrateBackfillSensorIndexes(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE sensor_rules ADD COLUMN IF NOT EXISTS version integer NOT NULL DEFAULT 1;`,
		`ALTER TABLE sensor_rules ADD COLUMN IF NOT EXISTS scan_interval_value integer NOT NULL DEFAULT 1;`,
		`ALTER TABLE sensor_rules ADD COLUMN IF NOT EXISTS scan_interval_unit varchar(16) NOT NULL DEFAULT 'hour';`,
		`ALTER TABLE sensor_rules ALTER COLUMN scan_interval_seconds SET DEFAULT 3600;`,
		`ALTER TABLE sensor_offsets ADD COLUMN IF NOT EXISTS rule_version integer NOT NULL DEFAULT 1;`,
		`ALTER TABLE sensor_events ADD COLUMN IF NOT EXISTS rule_version integer NOT NULL DEFAULT 1;`,
		`ALTER TABLE sensor_trigger_runs ADD COLUMN IF NOT EXISTS rule_version integer NOT NULL DEFAULT 1;`,
		`UPDATE sensor_rules SET scan_interval_seconds = 3600 WHERE scan_interval_seconds IS NULL OR scan_interval_seconds < 3600;`,
		`UPDATE sensor_rules
		 SET scan_interval_unit = CASE
		   WHEN scan_interval_unit IS NULL OR scan_interval_unit = '' THEN
		     CASE
		       WHEN scan_interval_seconds % 2592000 = 0 THEN 'month'
		       WHEN scan_interval_seconds % 86400 = 0 THEN 'day'
		       ELSE 'hour'
		     END
		   ELSE scan_interval_unit
		 END;`,
		`UPDATE sensor_rules
		 SET scan_interval_value = CASE
		   WHEN scan_interval_value IS NULL OR scan_interval_value < 1 THEN
		     CASE
		       WHEN scan_interval_unit = 'month' THEN GREATEST(scan_interval_seconds / 2592000, 1)
		       WHEN scan_interval_unit = 'day' THEN GREATEST(scan_interval_seconds / 86400, 1)
		       ELSE GREATEST(scan_interval_seconds / 3600, 1)
		     END
		   ELSE scan_interval_value
		 END;`,
		`UPDATE sensor_rules SET version = CASE WHEN version IS NULL OR version < 1 THEN 1 ELSE version END;`,
		`UPDATE sensor_offsets SET rule_version = CASE WHEN rule_version IS NULL OR rule_version < 1 THEN 1 ELSE rule_version END;`,
		`UPDATE sensor_events SET rule_version = CASE WHEN rule_version IS NULL OR rule_version < 1 THEN 1 ELSE rule_version END;`,
		`UPDATE sensor_trigger_runs SET rule_version = CASE WHEN rule_version IS NULL OR rule_version < 1 THEN 1 ELSE rule_version END;`,
		`DROP INDEX IF EXISTS idx_sensor_event_dedupe;`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_sensor_event_dedupe ON sensor_events (sensor_id, rule_version, snapshot_id, time_bucket_value);`,
		`CREATE INDEX IF NOT EXISTS idx_sensor_rules_due_scan ON sensor_rules (status, resource_scope, scan_claim_until, last_scan_at, updated_at);`,
		`CREATE INDEX IF NOT EXISTS idx_sensor_rules_scan_runner_due ON sensor_rules (status, scan_claim_until, last_scan_at, updated_at);`,
		`CREATE INDEX IF NOT EXISTS idx_sensor_events_scope_sensor_happened_created ON sensor_events (resource_scope, sensor_id, rule_version, happened_at DESC, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_sensor_trigger_runs_scope_event_created ON sensor_trigger_runs (resource_scope, event_id, created_at ASC);`,
	}

	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("run backfill sensor index migration %q: %w", statement, err)
		}
	}

	return nil
}

func migrateJobAccelerationIndexes(db *gorm.DB) error {
	statements := []string{
		fmt.Sprintf(`UPDATE job_acceleration_configs SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal'), created_by = COALESCE(created_by, ''), catalog = COALESCE(NULLIF(catalog, ''), 'lakehouse');`, domain.PlatformTenantID),
		fmt.Sprintf(`UPDATE job_acceleration_statuses SET tenant_id = COALESCE(NULLIF(tenant_id, ''), '%s'), resource_scope = COALESCE(NULLIF(resource_scope, ''), 'platform_internal'), catalog = COALESCE(NULLIF(catalog, ''), 'lakehouse');`, domain.PlatformTenantID),
		`CREATE INDEX IF NOT EXISTS idx_job_acceleration_configs_scope_catalog_table ON job_acceleration_configs (resource_scope, tenant_id, catalog, database_name, table_name);`,
		`CREATE INDEX IF NOT EXISTS idx_job_acceleration_configs_scope_enabled_updated ON job_acceleration_configs (resource_scope, tenant_id, enabled, updated_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_job_acceleration_statuses_scope_catalog_table ON job_acceleration_statuses (resource_scope, tenant_id, catalog, database_name, table_name);`,
		`CREATE INDEX IF NOT EXISTS idx_job_acceleration_statuses_scope_state_sync ON job_acceleration_statuses (resource_scope, tenant_id, state, last_sync_at DESC, updated_at DESC);`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("run job acceleration migration %q: %w", statement, err)
		}
	}
	return nil
}

func migrateManualBackfillIndexes(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE IF EXISTS manual_backfill_batches ALTER COLUMN request_fingerprint TYPE varchar(64);`,
		`CREATE INDEX IF NOT EXISTS idx_manual_backfill_batches_scope_created ON manual_backfill_batches (resource_scope, tenant_id, created_at DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_manual_backfill_batches_scope_status_created ON manual_backfill_batches (resource_scope, tenant_id, status, created_at DESC, id DESC);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_manual_backfill_batches_idempotency ON manual_backfill_batches (resource_scope, tenant_id, idempotency_key) WHERE idempotency_key <> '';`,
		`CREATE INDEX IF NOT EXISTS idx_manual_backfill_batches_active ON manual_backfill_batches (status, updated_at, id) WHERE status IN ('queued', 'running');`,
		`CREATE INDEX IF NOT EXISTS idx_manual_backfill_instances_batch_status ON manual_backfill_instances (batch_id, status, sequence);`,
		`CREATE INDEX IF NOT EXISTS idx_manual_backfill_instances_claimable ON manual_backfill_instances (status, claim_until, next_poll_at, created_at, id) WHERE status IN ('queued', 'dispatching', 'running');`,
		`CREATE INDEX IF NOT EXISTS idx_manual_backfill_instances_running_poll ON manual_backfill_instances (next_poll_at ASC NULLS FIRST, updated_at ASC, id ASC) WHERE status = 'running';`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("run manual backfill migration %q: %w", statement, err)
		}
	}
	return nil
}
