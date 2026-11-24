package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildManagedBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	snapshotTableName := sourceSnapshotTableName(job, table)
	sourceSQL, err := s.buildManagedSourceBootstrapSQL(source, table, snapshotTableName)
	if err != nil {
		return "", err
	}
	sections := []string{
		s.buildManagedCatalogBootstrapSQL(job),
		sourceSQL,
		s.buildManagedContextBootstrapSQL(job),
	}
	return wrapManagedBootstrapSQL(sections), nil
}

func (s *ArtifactTemplateService) buildManagedCatalogBootstrapSQL(job domain.SyncJob) string {
	return s.buildManagedCatalogBootstrapSQLForCatalog(job.TargetCatalog)
}

func (s *ArtifactTemplateService) buildManagedCatalogBootstrapSQLForCatalog(catalog string) string {
	return fmt.Sprintf(`CREATE CATALOG %s WITH (
  'type' = 'iceberg',
  'catalog-type' = 'rest',
  'uri' = '%s',
  'warehouse' = '%s',
  'io-impl' = 'org.apache.iceberg.aws.s3.S3FileIO',
  'rest.auth.type' = 'basic',
  'rest.auth.basic.username' = '%s',
  'rest.auth.basic.password' = '%s',
  's3.endpoint' = '%s',
  's3.path-style-access' = '%s',
  's3.access-key-id' = '%s',
  's3.secret-access-key' = '%s'
);`,
		catalog,
		s.cfg.AmoroRestURI,
		s.cfg.AmoroWarehouse,
		s.cfg.AmoroUsername,
		s.cfg.AmoroPassword,
		s.cfg.S3Endpoint,
		s.cfg.S3PathStyleAccess,
		s.cfg.S3AccessKey,
		s.cfg.S3SecretKey,
	)
}

func (s *ArtifactTemplateService) buildManagedSourceBootstrapSQL(source domain.SourceInstance, table domain.SourceTable, snapshotTableName string) (string, error) {
	if source.Type == domain.SourceTypeExcel {
		return buildManagedExcelSourceBootstrapSQL(table, snapshotTableName)
	}
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		snapshotTableName,
		snapshotTableName,
		strings.Join(sourceColumnDefs(table, source), ",\n"),
		strings.Join(sourceConnectorOptions(source, table), ",\n"),
	), nil
}

func (s *ArtifactTemplateService) buildManagedContextBootstrapSQL(job domain.SyncJob) string {
	return fmt.Sprintf(`USE CATALOG %s;
CREATE DATABASE IF NOT EXISTS %s;
USE %s;`,
		job.TargetCatalog,
		job.TargetDatabase,
		job.TargetDatabase,
	)
}

func (s *ArtifactTemplateService) buildCustomSQLWithManagedBootstrap(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, userSQL string) (string, error) {
	if !shouldInjectManagedBootstrap(userSQL) || isSelfManagedCustomSQL(userSQL, job.TargetCatalog) {
		return userSQL, nil
	}

	snapshotTableName := resolveCustomSQLSnapshotTableName(job, table, userSQL)
	sections := make([]string, 0, 3)
	if !hasCreateCatalogStatement(userSQL, job.TargetCatalog) {
		sections = append(sections, s.buildManagedCatalogBootstrapSQL(job))
	}
	if !hasCreateSnapshotTableStatement(userSQL, snapshotTableName) {
		sourceSQL, err := s.buildManagedSourceBootstrapSQL(source, table, snapshotTableName)
		if err != nil {
			return "", err
		}
		sections = append(sections, sourceSQL)
	}
	if contextSection := buildManagedContextSectionIfMissing(userSQL, job.TargetCatalog, job.TargetDatabase); contextSection != "" {
		sections = append(sections, contextSection)
	}

	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	if bootstrapSQL == "" {
		return userSQL, nil
	}
	return bootstrapSQL + "\n\n" + userSQL, nil
}

func validateJobSourceCompatibility(source domain.SourceInstance) error {
	if source.Type == domain.SourceTypeExcel {
		return nil
	}
	if source.Type != domain.SourceTypeClickHouse {
		return nil
	}

	protocol := strings.ToLower(strings.TrimSpace(source.Protocol))
	if protocol == "" || protocol == string(domain.ClickHouseProtocolHTTP) || protocol == string(domain.ClickHouseProtocolHTTPS) {
		return nil
	}

	return errors.New("ClickHouse native 协议当前仅支持连接测试和探表，任务发布请改用 HTTP 协议端口")
}

func shouldInjectManagedBootstrap(sql string) bool {
	normalized := strings.TrimSpace(sql)
	if normalized == "" {
		return false
	}
	return !strings.Contains(strings.ToLower(normalized), strings.ToLower("-- lakehouse-platform bootstrap:start"))
}

func isSelfManagedCustomSQL(sql string, targetCatalog string) bool {
	return hasAnyCreateCatalogStatement(sql) || hasCreateCatalogStatement(sql, targetCatalog)
}

func wrapManagedBootstrapSQL(sections []string) string {
	trimmed := make([]string, 0, len(sections))
	for _, section := range sections {
		section = strings.TrimSpace(section)
		if section != "" {
			trimmed = append(trimmed, section)
		}
	}
	if len(trimmed) == 0 {
		return ""
	}
	return "-- lakehouse-platform bootstrap:start\n" + strings.Join(trimmed, "\n\n") + "\n-- lakehouse-platform bootstrap:end"
}

func buildManagedContextSectionIfMissing(sql string, targetCatalog string, targetDatabase string) string {
	statements := make([]string, 0, 3)
	if !hasUseCatalogStatement(sql, targetCatalog) {
		statements = append(statements, fmt.Sprintf("USE CATALOG %s;", targetCatalog))
	}
	if !hasCreateDatabaseStatement(sql, targetDatabase) {
		statements = append(statements, fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s;", targetDatabase))
	}
	if !hasUseDatabaseStatement(sql, targetDatabase) {
		statements = append(statements, fmt.Sprintf("USE %s;", targetDatabase))
	}
	return strings.Join(statements, "\n")
}

func buildManagedLakehouseSourceContextSectionIfMissing(sql string, sourceCatalog string, sourceDatabase string) string {
	statements := make([]string, 0, 2)
	if !hasUseCatalogStatement(sql, sourceCatalog) {
		statements = append(statements, fmt.Sprintf("USE CATALOG %s;", sourceCatalog))
	}
	if !hasUseDatabaseStatement(sql, sourceDatabase) {
		statements = append(statements, fmt.Sprintf("USE %s;", sourceDatabase))
	}
	return strings.Join(statements, "\n")
}

func hasCreateCatalogStatement(sql string, catalog string) bool {
	return matchSQLStatement(sql, `\bcreate\s+catalog\s+(?:if\s+not\s+exists\s+)?%s\b`, catalog)
}

func hasAnyCreateCatalogStatement(sql string) bool {
	return regexp.MustCompile(`(?is)\bcreate\s+catalog\b`).MatchString(sql)
}

func hasCreateSnapshotTableStatement(sql string, table string) bool {
	qualifiedTable := `(?:default_catalog\s*\.\s*default_database\s*\.\s*)?%s`
	return matchSQLStatement(sql, `\bcreate\s+table\s+(?:if\s+not\s+exists\s+)?`+qualifiedTable+`\b`, table)
}

func hasUseCatalogStatement(sql string, catalog string) bool {
	return matchSQLStatement(sql, `(?:^|[;\n\r])\s*use\s+catalog\s+%s\b`, catalog)
}

func hasCreateDatabaseStatement(sql string, database string) bool {
	return matchSQLStatement(sql, `\bcreate\s+database\s+(?:if\s+not\s+exists\s+)?%s\b`, database)
}

func hasUseDatabaseStatement(sql string, database string) bool {
	return matchSQLStatement(sql, `(?:^|[;\n\r])\s*use\s+%s\b`, database)
}

func matchSQLStatement(sql string, pattern string, identifier string) bool {
	identifierPattern := sqlIdentifierPattern(identifier)
	return regexp.MustCompile(`(?is)` + fmt.Sprintf(pattern, identifierPattern)).MatchString(sql)
}

func sqlIdentifierPattern(identifier string) string {
	escaped := regexp.QuoteMeta(identifier)
	return fmt.Sprintf("(?:`%s`|%s)", escaped, escaped)
}

func sourceSnapshotTableName(job domain.SyncJob, table domain.SourceTable) string {
	return sqlIdentifier(fmt.Sprintf("%s_%s_snapshot", job.ID, table.TableName))
}

func resolveCustomSQLSnapshotTableName(job domain.SyncJob, table domain.SourceTable, sql string) string {
	if referenced := extractReferencedSnapshotTableName(sql); referenced != "" {
		return referenced
	}
	return sourceSnapshotTableName(job, table)
}

func extractReferencedSnapshotTableName(sql string) string {
	patterns := []*regexp.Regexp{
		regexp.MustCompile("(?is)\\bdefault_catalog\\s*\\.\\s*default_database\\s*\\.\\s*`?([a-zA-Z0-9_]+_snapshot)`?"),
		regexp.MustCompile("(?is)\\b(?:from|join)\\s+`?([a-zA-Z0-9_]+_snapshot)`?\\b"),
	}
	for _, pattern := range patterns {
		matches := pattern.FindStringSubmatch(sql)
		if len(matches) > 1 {
			return stripQuotedIdentifier(matches[1])
		}
	}
	return ""
}

func stripQuotedIdentifier(value string) string {
	return strings.Trim(strings.TrimSpace(value), "`")
}
