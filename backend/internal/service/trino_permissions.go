package service

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

type trinoTableReference struct {
	Catalog  string
	Database string
	Table    string
	Target   bool
}

type trinoRequiredPermission struct {
	Reference trinoTableReference
	Action    domain.DataPermissionAction
}

// authorizeTrinoSQL keeps the platform permission-group check during migration.
// In `both` mode it complements Trino native access control; once the cluster
// rules endpoint is verified, `trino` mode leaves final library/table
// enforcement to Trino.
func (s *TrinoQueryService) authorizeTrinoSQL(authContext AuthContext, input TrinoQueryInput, sqlText string) error {
	if authContext.GlobalRole == domain.GlobalRoleSuperAdmin {
		return nil
	}
	// Unit callers that do not wire a repository exercise only JWT forwarding.
	// Real auth contexts always carry a user ID and serve.go injects the store.
	if s == nil || s.auth == nil || s.auth.store == nil {
		return nil
	}
	if strings.TrimSpace(authContext.User.ID) == "" {
		return errors.New("当前账号无法校验 SQL 权限")
	}
	groups, err := s.auth.store.ListPermissionGroupsForUserTenant(authContext.User.ID, authContext.CurrentTenantID)
	if err != nil {
		return fmt.Errorf("读取 SQL 权限组: %w", err)
	}
	required, err := requiredTrinoPermissions(sqlText, input, s.cfg.TrinoCatalog)
	if err != nil {
		return err
	}
	// Scalar queries and harmless metadata statements (for example SELECT 1)
	// have no table to authorize. Table-bearing statements always produce at
	// least one required privilege below.
	if len(required) == 0 {
		return nil
	}
	for _, privilege := range required {
		if !hasTrinoPermission(groups, privilege.Reference, privilege.Action) {
			return fmt.Errorf("无权执行 %s：%s.%s", privilege.Action, privilege.Reference.Database, privilege.Reference.Table)
		}
	}
	return nil
}

func requiredTrinoPermissions(sqlText string, input TrinoQueryInput, configuredCatalog string) ([]trinoRequiredPermission, error) {
	tokens := tokenizeLineageSQL(sqlText)
	if len(tokens) == 0 {
		return nil, errors.New("SQL 不能为空")
	}
	keyword, keywordIndex := firstTrinoSQLKeyword(tokens)
	if keyword == "" {
		return nil, errors.New("无法识别 SQL 操作")
	}
	if keyword == "explain" {
		keyword, keywordIndex = nextTrinoSQLKeyword(tokens, keywordIndex+1)
	}
	if keyword == "with" {
		keyword, keywordIndex = classifyTrinoWithStatement(tokens, keywordIndex)
	}
	action := domain.DataPermissionAction(strings.ToLower(keyword))
	if keyword == "with" || keyword == "select" || keyword == "table" || keyword == "values" || keyword == "show" || keyword == "use" {
		action = domain.DataPermissionActionSelect
	}
	switch action {
	case domain.DataPermissionActionSelect:
		refs, err := collectTrinoSelectReferences(tokens, input, configuredCatalog)
		if err != nil {
			return nil, err
		}
		return trinoPrivilegesForReferences(refs, action)
	case domain.DataPermissionActionInsert:
		rawTarget, _, ok := readTrinoTarget(tokens, keywordIndex+1, "into", "overwrite")
		if !ok {
			return nil, errors.New("无法识别 INSERT 目标表")
		}
		// Scan the complete statement so CTE sources before the INSERT target are
		// included and expanded to their physical tables.
		refs, err := collectTrinoSelectReferences(tokens, input, configuredCatalog)
		if err != nil {
			return nil, err
		}
		target, err := normalizeTrinoReference(rawTarget, input, configuredCatalog)
		if err != nil {
			return nil, err
		}
		required := []trinoRequiredPermission{{Reference: target, Action: domain.DataPermissionActionInsert}}
		for _, ref := range refs {
			if sameTrinoReference(ref, target) {
				continue
			}
			required = append(required, trinoRequiredPermission{Reference: ref, Action: domain.DataPermissionActionSelect})
		}
		return dedupeTrinoPrivileges(required), nil
	case domain.DataPermissionActionUpdate, domain.DataPermissionActionDelete:
		rawTarget, _, ok := readTrinoTarget(tokens, keywordIndex+1, "from")
		if !ok {
			return nil, fmt.Errorf("无法识别 %s 目标表", strings.ToUpper(keyword))
		}
		target, err := normalizeTrinoReference(rawTarget, input, configuredCatalog)
		if err != nil {
			return nil, err
		}
		required := []trinoRequiredPermission{{Reference: target, Action: action}}
		refs, err := collectTrinoSelectReferences(tokens, input, configuredCatalog)
		if err != nil {
			return nil, err
		}
		for _, ref := range refs {
			if sameTrinoReference(ref, target) {
				continue
			}
			required = append(required, trinoRequiredPermission{Reference: ref, Action: domain.DataPermissionActionSelect})
		}
		return dedupeTrinoPrivileges(required), nil
	case "drop":
		rawTarget, _, ok := readTrinoTarget(tokens, keywordIndex+1, "table", "view", "schema")
		if !ok {
			return nil, errors.New("无法识别 DROP 目标")
		}
		target, err := normalizeTrinoReference(rawTarget, input, configuredCatalog)
		if err != nil {
			return nil, err
		}
		return []trinoRequiredPermission{{Reference: target, Action: domain.DataPermissionActionDrop}}, nil
	case "describe", "desc":
		rawTarget, _, ok := readTrinoTarget(tokens, keywordIndex+1)
		if !ok {
			return nil, errors.New("无法识别 DESCRIBE 目标表")
		}
		target, err := normalizeTrinoReference(rawTarget, input, configuredCatalog)
		if err != nil {
			return nil, err
		}
		return []trinoRequiredPermission{{Reference: target, Action: domain.DataPermissionActionSelect}}, nil
	case "create", "alter", "truncate", "call", "grant", "revoke":
		return nil, fmt.Errorf("暂不支持 SQL 操作：%s", strings.ToUpper(keyword))
	default:
		return nil, fmt.Errorf("暂不支持 SQL 操作：%s", strings.ToUpper(keyword))
	}
}

func collectTrinoSelectReferences(tokens []lineageSQLToken, input TrinoQueryInput, configuredCatalog string) ([]trinoTableReference, error) {
	tables := collectLineageSQLSelectSources(tokens, 0, len(tokens), map[string][]lineageSQLTableName{}, nil)
	result := make([]trinoTableReference, 0, len(tables))
	for _, table := range tables {
		ref, err := normalizeTrinoReference(table, input, configuredCatalog)
		if err != nil {
			return nil, err
		}
		result = append(result, ref)
	}
	return dedupeTrinoReferences(result), nil
}

func trinoPrivilegesForReferences(refs []trinoTableReference, action domain.DataPermissionAction) ([]trinoRequiredPermission, error) {
	result := make([]trinoRequiredPermission, 0, len(refs))
	for _, ref := range refs {
		result = append(result, trinoRequiredPermission{Reference: ref, Action: action})
	}
	return result, nil
}

func readTrinoTarget(tokens []lineageSQLToken, start int, modifiers ...string) (lineageSQLTableName, int, bool) {
	modifierSet := make(map[string]struct{}, len(modifiers))
	for _, modifier := range modifiers {
		modifierSet[modifier] = struct{}{}
	}
	for start < len(tokens) {
		if _, ok := modifierSet[strings.ToLower(tokens[start].Lower)]; ok {
			start++
			if start+2 < len(tokens) && isLineageSQLKeywordToken(tokens[start], "if") && isLineageSQLKeywordToken(tokens[start+1], "not") && isLineageSQLKeywordToken(tokens[start+2], "exists") {
				start += 3
			}
			break
		}
		if tokens[start].Lower == "if" || tokens[start].Lower == "not" || tokens[start].Lower == "exists" {
			start++
			continue
		}
		break
	}
	return readLineageSQLTableName(tokens, start, len(tokens))
}

func normalizeTrinoReference(table lineageSQLTableName, input TrinoQueryInput, configuredCatalog string) (trinoTableReference, error) {
	parts := make([]string, 0, len(table.Parts))
	for _, part := range table.Parts {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 || len(parts) > 3 {
		return trinoTableReference{}, errors.New("SQL 中的库表名称格式无效")
	}
	catalog := strings.TrimSpace(input.Catalog)
	if catalog == "" {
		catalog = strings.TrimSpace(configuredCatalog)
	}
	database := strings.TrimSpace(input.Schema)
	tableName := ""
	switch len(parts) {
	case 3:
		if catalog != "" && !strings.EqualFold(parts[0], catalog) {
			return trinoTableReference{}, fmt.Errorf("只允许访问 Trino Catalog %s", catalog)
		}
		catalog, database, tableName = parts[0], parts[1], parts[2]
	case 2:
		database, tableName = parts[0], parts[1]
	case 1:
		tableName = parts[0]
	}
	if database == "" || tableName == "" {
		return trinoTableReference{}, errors.New("SQL 中的表必须包含 database.table")
	}
	return trinoTableReference{Catalog: strings.ToLower(catalog), Database: strings.ToLower(database), Table: strings.ToLower(tableName)}, nil
}

func hasTrinoPermission(groups []domain.PermissionGroup, ref trinoTableReference, action domain.DataPermissionAction) bool {
	for _, group := range groups {
		for _, rule := range group.Rules {
			if !trinoPatternMatches(rule.Database, ref.Database) || !trinoPatternMatches(rule.Table, ref.Table) {
				continue
			}
			for _, allowed := range rule.Actions {
				if allowed == action {
					return true
				}
			}
		}
	}
	return false
}

func trinoPatternMatches(pattern, value string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	value = strings.ToLower(strings.TrimSpace(value))
	if pattern == "" || value == "" {
		return false
	}
	matched, err := path.Match(pattern, value)
	return err == nil && matched
}

func firstTrinoSQLKeyword(tokens []lineageSQLToken) (string, int) {
	for i, token := range tokens {
		if token.Identifier {
			return strings.ToLower(token.Lower), i
		}
	}
	return "", -1
}

func nextTrinoSQLKeyword(tokens []lineageSQLToken, start int) (string, int) {
	for i := start; i < len(tokens); i++ {
		if tokens[i].Identifier {
			return strings.ToLower(tokens[i].Lower), i
		}
	}
	return "", -1
}

func classifyTrinoWithStatement(tokens []lineageSQLToken, withIndex int) (string, int) {
	depth := 0
	for i := withIndex + 1; i < len(tokens); i++ {
		switch tokens[i].Text {
		case "(":
			depth++
		case ")":
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && tokens[i].Identifier {
				value := strings.ToLower(tokens[i].Lower)
				switch value {
				case "select", "insert", "update", "delete":
					return value, i
				}
			}
		}
	}
	return "with", withIndex
}

func sameTrinoReference(left, right trinoTableReference) bool {
	return strings.EqualFold(left.Catalog, right.Catalog) && strings.EqualFold(left.Database, right.Database) && strings.EqualFold(left.Table, right.Table)
}

func dedupeTrinoReferences(values []trinoTableReference) []trinoTableReference {
	seen := map[string]struct{}{}
	result := make([]trinoTableReference, 0, len(values))
	for _, value := range values {
		key := value.Catalog + "\x00" + value.Database + "\x00" + value.Table
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}

func dedupeTrinoPrivileges(values []trinoRequiredPermission) []trinoRequiredPermission {
	seen := map[string]struct{}{}
	result := make([]trinoRequiredPermission, 0, len(values))
	for _, value := range values {
		key := value.Reference.Catalog + "\x00" + value.Reference.Database + "\x00" + value.Reference.Table + "\x00" + string(value.Action)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}
