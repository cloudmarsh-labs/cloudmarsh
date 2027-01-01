package service

import (
	"fmt"
	"strings"
	"unicode"

	"lakehouse-platform/backend/internal/domain"
)

// cdcYAMLTargetMapping is the single effective sink mapping used by create,
// update, preview, release and detail responses. Keeping the resolution in one
// place prevents the form fields and the generated route from drifting apart.
type cdcYAMLTargetMapping struct {
	Catalog   string
	Database  string
	Table     string
	RouteMode domain.CDCYAMLRouteMode
}

func cdcYAMLTargetRouteModes(targetSourceID string) []domain.CDCYAMLRouteMode {
	if isLakehouseEndpoint(targetSourceID) {
		return []domain.CDCYAMLRouteMode{
			domain.CDCYAMLRouteSameName,
			domain.CDCYAMLRouteDatabasePrefix,
			domain.CDCYAMLRouteCustomTable,
		}
	}
	// External sinks (currently MongoDB) keep their own naming rules and do
	// not inherit the lakehouse catalog/database-prefix/custom-table options.
	return []domain.CDCYAMLRouteMode{domain.CDCYAMLRouteSameName}
}

func cdcYAMLRouteModeSupported(targetSourceID string, mode domain.CDCYAMLRouteMode) bool {
	for _, supported := range cdcYAMLTargetRouteModes(targetSourceID) {
		if supported == mode {
			return true
		}
	}
	return false
}

func resolveCDCYAMLTargetMapping(
	targetSourceID string,
	target domain.SourceInstance,
	selection cdcYAMLSourceSelection,
	routeMode domain.CDCYAMLRouteMode,
	targetCatalog string,
	targetDatabase string,
	targetTable string,
	preserveLegacyTargetTable bool,
) (cdcYAMLTargetMapping, error) {
	mapping := cdcYAMLTargetMapping{
		Catalog:   strings.TrimSpace(targetCatalog),
		Database:  strings.TrimSpace(targetDatabase),
		Table:     strings.TrimSpace(targetTable),
		RouteMode: normalizeCDCYAMLRouteMode(routeMode),
	}

	if isLakehouseEndpoint(targetSourceID) {
		mapping.Catalog = valueOrDefault(mapping.Catalog, "lakehouse")
		if mapping.Database == "" {
			mapping.Database = cdcYAMLDefaultLakehouseDatabase(selection.Source.Type, selection.Database)
		}
		if mapping.Database == "" {
			return cdcYAMLTargetMapping{}, fmt.Errorf("请选择 CDC 任务的目标库")
		}
	} else {
		// External targets decide their own namespace; never send a lakehouse
		// catalog for them.
		mapping.Catalog = ""
		if mapping.RouteMode != domain.CDCYAMLRouteSameName {
			return cdcYAMLTargetMapping{}, fmt.Errorf("CDC 任务外部目标仅支持同名映射")
		}
		if mapping.Database == "" {
			mapping.Database = strings.TrimSpace(target.DatabaseName)
		}
		if mapping.Database == "" {
			return cdcYAMLTargetMapping{}, fmt.Errorf("请选择 CDC 任务的目标库")
		}
	}

	multiOrDatabase := selection.Scope == domain.CDCYAMLCaptureScopeDatabase || len(selection.Tables) > 1
	if multiOrDatabase {
		switch mapping.RouteMode {
		case domain.CDCYAMLRouteCustomTable:
			return cdcYAMLTargetMapping{}, fmt.Errorf("自定义目标表名仅支持单表同步")
		case domain.CDCYAMLRouteCustom:
			return cdcYAMLTargetMapping{}, fmt.Errorf("旧版自定义 YAML 路由仅支持已有手工 YAML 任务")
		}
		mapping.RouteMode = domain.CDCYAMLRouteSameName
		mapping.Table = "*"
		if err := validateCDCYAMLMappingConflicts(selection, mapping); err != nil {
			return cdcYAMLTargetMapping{}, err
		}
		return mapping, nil
	}

	anchor := selection.anchorTable()
	sourceTableName := strings.TrimSpace(anchor.TableName)
	if sourceTableName == "" {
		return cdcYAMLTargetMapping{}, fmt.Errorf("CDC 任务缺少有效的源表或集合")
	}

	switch mapping.RouteMode {
	case domain.CDCYAMLRouteDatabasePrefix:
		database := valueOrDefault(strings.TrimSpace(anchor.DatabaseName), strings.TrimSpace(selection.Database))
		mapping.Table = sqlIdentifier(strings.Join(nonEmptyStrings(database, sourceTableName), "_"))
	case domain.CDCYAMLRouteCustomTable:
		if mapping.Table == "" {
			return cdcYAMLTargetMapping{}, fmt.Errorf("自定义目标表名不能为空")
		}
		if err := validateCDCYAMLCustomTableName(mapping.Table); err != nil {
			return cdcYAMLTargetMapping{}, err
		}
	case domain.CDCYAMLRouteCustom:
		// Legacy advanced YAML: keep the persisted target table untouched.
		mapping.Table = valueOrDefault(mapping.Table, sourceTableName)
	default:
		mapping.RouteMode = domain.CDCYAMLRouteSameName
		if preserveLegacyTargetTable {
			// Jobs created before route modes only stored the top-level target
			// table; editing them must not retarget the sink.
			mapping.Table = valueOrDefault(mapping.Table, sourceTableName)
		} else {
			mapping.Table = sourceTableName
		}
	}

	if err := validateCDCYAMLMappingConflicts(selection, mapping); err != nil {
		return cdcYAMLTargetMapping{}, err
	}
	return mapping, nil
}

func validateCDCYAMLMappingConflicts(selection cdcYAMLSourceSelection, mapping cdcYAMLTargetMapping) error {
	if mapping.Table != "*" {
		if err := validateCDCYAMLTargetTableName(mapping.Table); err != nil {
			return err
		}
	}
	if selection.Scope == domain.CDCYAMLCaptureScopeDatabase {
		// Whole-database capture expands to every usable table in the source
		// database. Validate against that list so case-only duplicates are
		// rejected before two sources collapse into one Iceberg table.
		tables := selection.DatabaseTables
		if len(tables) == 0 {
			tables = selection.Tables
		}
		return validateCDCYAMLSourceTableNameConflicts(tables, mapping.Database)
	}
	if len(selection.Tables) <= 1 {
		return nil
	}

	// Multi-table same-name mappings are the only route offered for multis;
	// case-insensitive duplicates would silently write two sources to one
	// Iceberg table, so stop before preview/publish.
	return validateCDCYAMLSourceTableNameConflicts(selection.Tables, mapping.Database)
}

func validateCDCYAMLSourceTableNameConflicts(tables []domain.SourceTable, targetDatabase string) error {
	seen := make(map[string]string, len(tables))
	for _, table := range tables {
		name := strings.TrimSpace(table.TableName)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if previous, ok := seen[key]; ok && !strings.EqualFold(previous, name) {
			return fmt.Errorf(
				"CDC 任务目标表映射冲突：源表 %s 和 %s 大小写归一后都会写入 %s.%s",
				previous,
				name,
				targetDatabase,
				name,
			)
		}
		if previous, ok := seen[key]; ok {
			return fmt.Errorf(
				"CDC 任务目标表映射冲突：源表 %s 重复映射到 %s.%s",
				previous,
				targetDatabase,
				name,
			)
		}
		seen[key] = name
	}
	return nil
}

func validateCDCYAMLCustomTableName(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("自定义目标表名不能为空")
	}
	if value == "*" || strings.Contains(value, ".") || strings.Contains(value, "`") || strings.ContainsAny(value, " \t\r\n") {
		return fmt.Errorf("自定义目标表名只能填写表名，不能包含库名或完整路径")
	}
	for index, char := range value {
		if char == '_' || unicode.IsLetter(char) || (index > 0 && unicode.IsDigit(char)) {
			continue
		}
		return fmt.Errorf("自定义目标表名 %q 只能包含字母、数字和下划线，且不能以数字开头", value)
	}
	return nil
}

func validateCDCYAMLTargetTableName(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("CDC 任务目标表名不能为空")
	}
	if value == "*" {
		return nil
	}
	if strings.Contains(value, ".") || strings.Contains(value, "`") || strings.ContainsAny(value, " \t\r\n") {
		return fmt.Errorf("CDC 任务目标表名 %q 不能包含库名、路径或空白字符", value)
	}
	return nil
}
