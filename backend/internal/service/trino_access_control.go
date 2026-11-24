package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

// TrinoAccessControlService compiles the platform permission-group model into
// Trino's native file-based access-control document. The platform remains the
// policy source of truth, while Trino is the enforcement point for direct
// clients and for SQL sent through the platform.
type TrinoAccessControlService struct {
	store           *store.Repository
	catalog         string
	superAdminUser  string
	baseRulesFile   string
	baseRulesReader func(context.Context) ([]byte, error)
}

// SetBaseRulesReader configures an optional reader for the existing Trino
// access-control ConfigMap. It is preferred in Kubernetes because it avoids
// copying the Helm-managed access-control.json into a second ConfigMap.
func (s *TrinoAccessControlService) SetBaseRulesReader(reader func(context.Context) ([]byte, error)) {
	if s == nil {
		return
	}
	s.baseRulesReader = reader
}

type trinoAccessControlDocument struct {
	Catalogs []trinoCatalogRule `json:"catalogs,omitempty"`
	Schemas  []trinoSchemaRule  `json:"schemas,omitempty"`
	Tables   []trinoTableRule   `json:"tables,omitempty"`
}

type trinoCatalogRule struct {
	User    string `json:"user,omitempty"`
	Catalog string `json:"catalog"`
	Allow   string `json:"allow"`
}

type trinoSchemaRule struct {
	User    string `json:"user,omitempty"`
	Catalog string `json:"catalog,omitempty"`
	Schema  string `json:"schema,omitempty"`
	Owner   bool   `json:"owner"`
}

type trinoTableRule struct {
	User              string                  `json:"user,omitempty"`
	Catalog           string                  `json:"catalog,omitempty"`
	Schema            string                  `json:"schema,omitempty"`
	Table             string                  `json:"table,omitempty"`
	Privileges        []string                `json:"privileges"`
	Columns           []trinoColumnConstraint `json:"columns,omitempty"`
	Filter            string                  `json:"filter,omitempty"`
	FilterEnvironment *trinoAccessEnvironment `json:"filter_environment,omitempty"`
}

type trinoColumnConstraint struct {
	Name            string                  `json:"name"`
	Allow           *bool                   `json:"allow,omitempty"`
	Mask            string                  `json:"mask,omitempty"`
	MaskEnvironment *trinoAccessEnvironment `json:"mask_environment,omitempty"`
}

type trinoAccessEnvironment struct {
	User string `json:"user,omitempty"`
}

type trinoAccessPrincipal struct {
	Username string
	Admin    bool
	Rules    []domain.DataPermissionRule
}

func NewTrinoAccessControlService(repo *store.Repository, catalog, superAdminUser string, baseRulesFiles ...string) *TrinoAccessControlService {
	baseRulesFile := ""
	if len(baseRulesFiles) > 0 {
		baseRulesFile = baseRulesFiles[0]
	}
	return &TrinoAccessControlService{
		store:          repo,
		catalog:        strings.TrimSpace(catalog),
		superAdminUser: strings.TrimSpace(superAdminUser),
		baseRulesFile:  strings.TrimSpace(baseRulesFile),
	}
}

// RulesJSON returns a deterministic, complete allow-list document. It is
// intended for Trino's security.config-file HTTP endpoint or a ConfigMap
// generated from the same output.
func (s *TrinoAccessControlService) RulesJSON() ([]byte, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("Trino access-control service is not initialized")
	}
	if s.catalog == "" {
		return nil, fmt.Errorf("Trino catalog is not configured")
	}
	principals, err := s.loadPrincipals()
	if err != nil {
		return nil, err
	}
	document := trinoAccessControlDocument{Tables: make([]trinoTableRule, 0)}
	if s.superAdminUser != "" {
		document.Catalogs = append(document.Catalogs, trinoCatalogRule{User: regexp.QuoteMeta(s.superAdminUser), Catalog: ".*", Allow: "all"})
		document.Schemas = append(document.Schemas, trinoSchemaRule{User: regexp.QuoteMeta(s.superAdminUser), Catalog: ".*", Schema: ".*", Owner: true})
		document.Tables = append(document.Tables, trinoTableRule{
			User:       regexp.QuoteMeta(s.superAdminUser),
			Catalog:    ".*",
			Schema:     ".*",
			Table:      ".*",
			Privileges: []string{"SELECT", "INSERT", "UPDATE", "DELETE", "OWNERSHIP", "GRANT_SELECT"},
		})
	}

	for _, principal := range principals {
		if principal.Admin || principal.Username == "" {
			continue
		}
		hasPrivileges := principalHasPrivileges(principal)
		if !hasPrivileges {
			// Generate an explicit user-scoped deny. This keeps a legacy
			// user-less allow rule from accidentally granting a platform user
			// that has no effective permission group.
			document.Catalogs = append(document.Catalogs,
				trinoCatalogRule{User: regexp.QuoteMeta(principal.Username), Catalog: regexp.QuoteMeta(s.catalog), Allow: "none"},
			)
			document.Tables = append(document.Tables, trinoTableRule{
				User:       regexp.QuoteMeta(principal.Username),
				Catalog:    regexp.QuoteMeta(s.catalog),
				Schema:     ".*",
				Table:      ".*",
				Privileges: []string{},
			})
			continue
		}
		// Keep catalog/schema visibility scoped to the authenticated platform
		// principal. A user-less allow rule would grant every static password
		// account access to the platform catalog.
		document.Catalogs = append(document.Catalogs,
			trinoCatalogRule{User: regexp.QuoteMeta(principal.Username), Catalog: regexp.QuoteMeta(s.catalog), Allow: "all"},
			trinoCatalogRule{User: regexp.QuoteMeta(principal.Username), Catalog: "system", Allow: "read-only"},
		)
		document.Schemas = append(document.Schemas,
			trinoSchemaRule{User: regexp.QuoteMeta(principal.Username), Catalog: regexp.QuoteMeta(s.catalog), Schema: ".*", Owner: false},
		)
		for _, rule := range principal.Rules {
			privileges := trinoPrivileges(rule.Actions)
			if len(privileges) == 0 {
				continue
			}
			document.Tables = append(document.Tables, trinoTableRule{
				User:              regexp.QuoteMeta(principal.Username),
				Catalog:           regexp.QuoteMeta(s.catalog),
				Schema:            globRegex(rule.Database),
				Table:             globRegex(rule.Table),
				Privileges:        privileges,
				Columns:           trinoColumns(rule.Columns),
				Filter:            strings.TrimSpace(rule.Filter),
				FilterEnvironment: trinoEnvironment(rule.FilterEnvironment),
			})
		}
		// A user-scoped catch-all deny must follow the specific grants. It
		// prevents a user-less static allow rule from granting tables that are
		// outside the user's effective permission groups.
		document.Tables = append(document.Tables, trinoTableRule{
			User:       regexp.QuoteMeta(principal.Username),
			Catalog:    regexp.QuoteMeta(s.catalog),
			Schema:     ".*",
			Table:      ".*",
			Privileges: []string{},
		})
	}

	document.Tables = mergeAndOrderTrinoTableRules(document.Tables)

	encoded, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("encode Trino access-control rules: %w", err)
	}
	encoded, err = s.mergeWithBaseRules(encoded)
	if err != nil {
		return nil, err
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, encoded, "", "  "); err != nil {
		return nil, fmt.Errorf("format merged Trino access-control rules: %w", err)
	}
	return append([]byte(pretty.String()), '\n'), nil
}

// mergeWithBaseRules preserves the existing static file rules (including
// password-authenticated accounts and any future Trino rule sections), while
// inserting platform-generated rules before static default-deny entries. The
// base file is read on every request so Trino's refresh cycle can pick up a
// changed mounted ConfigMap without restarting the platform API.
func (s *TrinoAccessControlService) mergeWithBaseRules(dynamicJSON []byte) ([]byte, error) {
	var baseJSON []byte
	var err error
	if s.baseRulesReader != nil {
		baseJSON, err = s.baseRulesReader(context.Background())
	} else if s.baseRulesFile != "" {
		baseJSON, err = os.ReadFile(s.baseRulesFile)
	}
	if s.baseRulesReader == nil && s.baseRulesFile == "" {
		return dynamicJSON, nil
	}
	if err != nil {
		if s.baseRulesReader != nil {
			return nil, fmt.Errorf("read Trino static access-control ConfigMap: %w", err)
		}
		return nil, fmt.Errorf("read Trino static access-control rules %q: %w", s.baseRulesFile, err)
	}
	var base map[string]json.RawMessage
	if err := json.Unmarshal(baseJSON, &base); err != nil {
		return nil, fmt.Errorf("decode Trino static access-control rules %q: %w", s.baseRulesFile, err)
	}
	if base == nil {
		return nil, fmt.Errorf("decode Trino static access-control rules %q: expected a JSON object", s.baseRulesFile)
	}
	var dynamic map[string]json.RawMessage
	if err := json.Unmarshal(dynamicJSON, &dynamic); err != nil {
		return nil, fmt.Errorf("decode generated Trino access-control rules: %w", err)
	}
	for _, section := range []string{"catalogs", "schemas", "tables"} {
		merged, err := mergeRuleSection(base[section], dynamic[section], section)
		if err != nil {
			return nil, err
		}
		if len(merged) > 0 {
			base[section], err = json.Marshal(merged)
			if err != nil {
				return nil, fmt.Errorf("encode merged Trino %s rules: %w", section, err)
			}
		} else if raw, ok := dynamic[section]; ok {
			base[section] = raw
		}
	}
	// Dynamic generation intentionally has no system_information section. Any
	// static system-information rules therefore remain untouched.
	return json.Marshal(base)
}

func mergeRuleSection(baseRaw, dynamicRaw json.RawMessage, section string) ([]json.RawMessage, error) {
	baseRules, err := rawRuleArray(baseRaw)
	if err != nil {
		return nil, fmt.Errorf("decode static Trino %s rules: %w", section, err)
	}
	dynamicRules, err := rawRuleArray(dynamicRaw)
	if err != nil {
		return nil, fmt.Errorf("decode generated Trino %s rules: %w", section, err)
	}
	if len(baseRules) == 0 {
		return dynamicRules, nil
	}
	if len(dynamicRules) == 0 {
		return baseRules, nil
	}
	staticUsers := make([]json.RawMessage, 0, len(baseRules))
	staticGeneric := make([]json.RawMessage, 0, len(baseRules))
	defaults := make([]json.RawMessage, 0)
	for _, rule := range baseRules {
		if isDefaultDenyRule(rule, section) {
			defaults = append(defaults, rule)
		} else if ruleHasUser(rule) {
			staticUsers = append(staticUsers, rule)
		} else {
			staticGeneric = append(staticGeneric, rule)
		}
	}
	// Dynamic platform principals must win when a legacy static rule happens to
	// use the same principal. Trino applies the first matching rule, so putting
	// static user rules first could silently shadow a newer permission-group
	// decision. Static-only accounts are still preserved below the dynamic
	// snapshot.
	result := make([]json.RawMessage, 0, len(baseRules)+len(dynamicRules))
	result = append(result, dynamicRules...)
	result = append(result, staticUsers...)
	result = append(result, staticGeneric...)
	result = append(result, defaults...)
	return result, nil
}

func rawRuleArray(raw json.RawMessage) ([]json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var values []json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, err
	}
	return values, nil
}

func isDefaultDenyRule(raw json.RawMessage, section string) bool {
	var common struct {
		User       string   `json:"user"`
		Catalog    string   `json:"catalog"`
		Schema     string   `json:"schema"`
		Table      string   `json:"table"`
		Allow      string   `json:"allow"`
		Privileges []string `json:"privileges"`
		Owner      bool     `json:"owner"`
	}
	if json.Unmarshal(raw, &common) != nil || strings.TrimSpace(common.User) != "" {
		return false
	}
	switch section {
	case "catalogs":
		return strings.EqualFold(strings.TrimSpace(common.Allow), "none")
	case "schemas":
		return common.Catalog == ".*" && common.Schema == ".*" && !common.Owner
	case "tables":
		return common.Catalog == ".*" && common.Schema == ".*" && common.Table == ".*" && len(common.Privileges) == 0
	default:
		return false
	}
}

func ruleHasUser(raw json.RawMessage) bool {
	var value struct {
		User string `json:"user"`
	}
	return json.Unmarshal(raw, &value) == nil && strings.TrimSpace(value.User) != ""
}

func mergeAndOrderTrinoTableRules(rules []trinoTableRule) []trinoTableRule {
	if len(rules) < 2 {
		return rules
	}
	merged := make(map[string]trinoTableRule, len(rules))
	for _, rule := range rules {
		key := strings.Join([]string{rule.User, rule.Catalog, rule.Schema, rule.Table}, "\x00")
		current, ok := merged[key]
		if !ok {
			current = rule
		}
		privileges := append(append([]string{}, current.Privileges...), rule.Privileges...)
		current.Privileges = uniqueSortedStrings(privileges)
		current.Filter = mergeTrinoFilters(current.Filter, rule.Filter)
		if current.FilterEnvironment == nil {
			current.FilterEnvironment = rule.FilterEnvironment
		}
		current.Columns = mergeTrinoColumns(current.Columns, rule.Columns)
		merged[key] = current
	}
	result := make([]trinoTableRule, 0, len(merged))
	for _, rule := range merged {
		result = append(result, rule)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].User != result[j].User {
			return result[i].User < result[j].User
		}
		left := trinoRuleSpecificity(result[i])
		right := trinoRuleSpecificity(result[j])
		if left != right {
			return left > right
		}
		return strings.Join([]string{result[i].Catalog, result[i].Schema, result[i].Table}, "\x00") < strings.Join([]string{result[j].Catalog, result[j].Schema, result[j].Table}, "\x00")
	})
	return result
}

func trinoEnvironment(environment *domain.DataPermissionEnvironment) *trinoAccessEnvironment {
	if environment == nil || strings.TrimSpace(environment.User) == "" {
		return nil
	}
	return &trinoAccessEnvironment{User: strings.TrimSpace(environment.User)}
}

// mergeTrinoFilters unions row filters coming from multiple permission groups.
// A user assigned to two groups should receive the union of both visible row
// sets; keeping only the first filter would make the result depend on group
// iteration order and could hide valid rows.
func mergeTrinoFilters(left, right string) string {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	// An omitted filter means unrestricted rows. Once any permission group
	// grants unrestricted access to the same table, the union is unrestricted.
	if left == "" || right == "" {
		return ""
	}
	if left == right {
		return left
	}
	return "(" + left + ") OR (" + right + ")"
}

func trinoColumns(columns []domain.DataPermissionColumn) []trinoColumnConstraint {
	if len(columns) == 0 {
		return nil
	}
	result := make([]trinoColumnConstraint, 0, len(columns))
	seen := make(map[string]struct{}, len(columns))
	for _, column := range columns {
		name := strings.TrimSpace(column.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, trinoColumnConstraint{
			Name: name, Allow: column.Allow, Mask: strings.TrimSpace(column.Mask),
			MaskEnvironment: trinoEnvironment(column.MaskEnvironment),
		})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func mergeTrinoColumns(left, right []trinoColumnConstraint) []trinoColumnConstraint {
	if len(left) == 0 {
		return right
	}
	if len(right) == 0 {
		return left
	}
	result := append([]trinoColumnConstraint{}, left...)
	index := make(map[string]int, len(result))
	for i, column := range result {
		index[column.Name] = i
	}
	for _, column := range right {
		at, ok := index[column.Name]
		if !ok {
			index[column.Name] = len(result)
			result = append(result, column)
			continue
		}
		// A hidden column is the restrictive outcome and must not be relaxed by
		// another group. When groups disagree on masking, retain a deterministic
		// mask instead of silently exposing the unmasked value.
		current := &result[at]
		if column.Allow != nil && !*column.Allow {
			falseValue := false
			current.Allow = &falseValue
			current.Mask = ""
			current.MaskEnvironment = nil
			continue
		}
		if current.Allow != nil && !*current.Allow {
			continue
		}
		if current.Mask == "" || (column.Mask != "" && column.Mask < current.Mask) {
			current.Mask = column.Mask
			current.MaskEnvironment = column.MaskEnvironment
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func trinoRuleSpecificity(rule trinoTableRule) int {
	score := 0
	for _, value := range []string{rule.Catalog, rule.Schema, rule.Table} {
		for _, r := range value {
			if r != '.' && r != '*' && r != '^' && r != '$' {
				score++
			}
		}
	}
	return score
}

func (s *TrinoAccessControlService) loadPrincipals() ([]trinoAccessPrincipal, error) {
	users, err := s.store.ListUsers()
	if err != nil {
		return nil, fmt.Errorf("list Trino access-control users: %w", err)
	}
	groups, err := s.store.ListPermissionGroups("")
	if err != nil {
		return nil, fmt.Errorf("list Trino access-control groups: %w", err)
	}
	groupByID := make(map[string]domain.PermissionGroup, len(groups))
	for _, group := range groups {
		groupByID[group.ID] = group
	}
	memberships, err := s.store.ListUserPermissionGroupMemberships()
	if err != nil {
		return nil, fmt.Errorf("list Trino access-control memberships: %w", err)
	}
	usersByID := make(map[string]domain.AppUser, len(users))
	for _, user := range users {
		usersByID[user.ID] = user
	}
	principalByKey := make(map[string]*trinoAccessPrincipal)
	userIDs := make([]string, 0, len(users))
	for _, user := range users {
		userIDs = append(userIDs, user.ID)
	}
	tenantMemberships, err := s.store.ListMembershipsByUserIDs(userIDs)
	if err != nil {
		return nil, fmt.Errorf("list Trino access-control tenant memberships: %w", err)
	}
	for _, membership := range tenantMemberships {
		user, ok := usersByID[membership.UserID]
		if !ok || strings.TrimSpace(membership.TenantID) == "" {
			continue
		}
		principal := trinoPrincipalForUser(user, membership.TenantID, s.superAdminUser)
		if principal.Admin || principal.Username == "" {
			continue
		}
		principalByKey[principal.Username] = &principal
	}
	for _, membership := range memberships {
		user, ok := usersByID[membership.UserID]
		if !ok || strings.TrimSpace(user.Username) == "" {
			continue
		}
		group, ok := groupByID[membership.PermissionGroupID]
		if !ok || group.TenantID != membership.TenantID {
			continue
		}
		principal := trinoPrincipalForUser(user, membership.TenantID, s.superAdminUser)
		if principal.Admin {
			continue
		}
		key := principal.Username
		current, exists := principalByKey[key]
		if !exists {
			current = &principal
			principalByKey[key] = current
		}
		current.Rules = append(current.Rules, group.Rules...)
	}
	result := make([]trinoAccessPrincipal, 0, len(principalByKey))
	for _, principal := range principalByKey {
		result = append(result, *principal)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Username < result[j].Username })
	return result, nil
}

func principalHasPrivileges(principal trinoAccessPrincipal) bool {
	for _, rule := range principal.Rules {
		if len(trinoPrivileges(rule.Actions)) > 0 && strings.TrimSpace(rule.Database) != "" && strings.TrimSpace(rule.Table) != "" {
			return true
		}
	}
	return false
}

func trinoPrincipalForUser(user domain.AppUser, tenantID, superAdminUser string) trinoAccessPrincipal {
	username := strings.TrimSpace(user.Username)
	if user.GlobalRole == domain.GlobalRoleSuperAdmin {
		return trinoAccessPrincipal{Username: strings.TrimSpace(superAdminUser), Admin: true}
	}
	return trinoAccessPrincipal{Username: trinoPrincipalName(username, tenantID)}
}

// trinoPrincipalName scopes ordinary platform identities to their current
// tenant. Trino's native access-control sees only the authenticated principal,
// so leaving the tenant out would union permissions when one account belongs
// to more than one tenant.
func trinoPrincipalName(username, tenantID string) string {
	username = strings.TrimSpace(username)
	tenantID = strings.TrimSpace(tenantID)
	if username == "" || tenantID == "" {
		return username
	}
	return username + "@" + tenantID
}

func trinoPrivileges(actions []domain.DataPermissionAction) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(actions))
	for _, action := range actions {
		privilege := ""
		switch action {
		case domain.DataPermissionActionSelect:
			privilege = "SELECT"
		case domain.DataPermissionActionInsert:
			privilege = "INSERT"
		case domain.DataPermissionActionUpdate:
			privilege = "UPDATE"
		case domain.DataPermissionActionDelete:
			privilege = "DELETE"
		case domain.DataPermissionActionDrop:
			// Trino models DROP TABLE as table OWNERSHIP.
			privilege = "OWNERSHIP"
		}
		if privilege == "" {
			continue
		}
		if _, exists := seen[privilege]; exists {
			continue
		}
		seen[privilege] = struct{}{}
		result = append(result, privilege)
	}
	sort.Strings(result)
	return result
}

func globRegex(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "(?!)"
	}
	var builder strings.Builder
	// The platform's existing table matcher is case-insensitive, so preserve
	// that behavior when compiling to Trino's regular-expression rules.
	builder.WriteString("(?i)^")
	for _, r := range value {
		switch r {
		case '*':
			builder.WriteString(".*")
		case '?':
			builder.WriteByte('.')
		default:
			builder.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	builder.WriteString("$")
	return builder.String()
}
