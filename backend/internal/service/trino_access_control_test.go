package service

import (
	"encoding/json"
	"os"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestMergeWithBaseRulesPreservesStaticUsersAndUnknownSections(t *testing.T) {
	base := `{
  "catalogs": [
    {"user":"legacy_readonly","catalog":"lakehouse","allow":"read-only"},
    {"catalog":".*","allow":"none"}
  ],
  "schemas": [{"catalog":".*","schema":".*","owner":false}],
  "tables": [{"user":"legacy_readonly","catalog":"lakehouse","schema":"ods","table":".*","privileges":["SELECT"]}],
  "system_information": [{"user":"legacy_readonly","allow":"read"}],
  "future_section": [{"name":"kept"}]
}`
	dir := t.TempDir()
	path := dir + "/base.json"
	if err := os.WriteFile(path, []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	service := &TrinoAccessControlService{baseRulesFile: path}
	dynamic := []byte(`{
  "catalogs": [{"user":"alice@tenant-a","catalog":"lakehouse","allow":"all"}],
  "schemas": [{"user":"alice@tenant-a","catalog":"lakehouse","schema":".*","owner":false}],
  "tables": [{"user":"alice@tenant-a","catalog":"lakehouse","schema":"(?i)^ods$","table":"(?i)^orders$","privileges":["SELECT"]}]
}`)
	merged, err := service.mergeWithBaseRules(dynamic)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(merged, &document); err != nil {
		t.Fatal(err)
	}
	for _, section := range []string{"catalogs", "schemas", "tables"} {
		var rules []map[string]any
		if err := json.Unmarshal(document[section], &rules); err != nil {
			t.Fatal(err)
		}
		if len(rules) < 2 {
			t.Fatalf("%s rules = %d, want static and dynamic rules", section, len(rules))
		}
		foundDynamic := false
		for _, rule := range rules {
			if rule["user"] == "alice@tenant-a" {
				foundDynamic = true
			}
		}
		if !foundDynamic {
			t.Fatalf("%s does not contain dynamic tenant principal", section)
		}
	}
	var catalogs []map[string]any
	if err := json.Unmarshal(document["catalogs"], &catalogs); err != nil {
		t.Fatal(err)
	}
	last := catalogs[len(catalogs)-1]
	if last["allow"] != "none" {
		t.Fatalf("catalog default deny is not last: %#v", last)
	}
	if _, ok := document["system_information"]; !ok {
		t.Fatal("system_information was dropped")
	}
	if _, ok := document["future_section"]; !ok {
		t.Fatal("unknown static section was dropped")
	}
}

func TestMergeWithBaseRulesDoesNotCreateUserlessDynamicCatalogRule(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/base.json"
	if err := os.WriteFile(path, []byte(`{"catalogs":[{"catalog":".*","allow":"none"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	service := &TrinoAccessControlService{baseRulesFile: path}
	merged, err := service.mergeWithBaseRules([]byte(`{"catalogs":[{"user":"alice@tenant-a","catalog":"lakehouse","allow":"all"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Catalogs []trinoCatalogRule `json:"catalogs"`
	}
	if err := json.Unmarshal(merged, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Catalogs) != 2 || document.Catalogs[0].User != "alice@tenant-a" || document.Catalogs[1].Allow != "none" {
		t.Fatalf("merged catalogs = %#v", document.Catalogs)
	}
}

func TestMergeRuleSectionPutsDynamicRulesBeforeCollidingStaticPrincipal(t *testing.T) {
	base := []byte(`[{"user":"alice@tenant-a","catalog":"lakehouse","schema":".*","table":".*","privileges":["SELECT"]}]`)
	dynamic := []byte(`[{"user":"alice@tenant-a","catalog":"lakehouse","schema":"(?i)^ods$","table":"(?i)^orders$","privileges":["INSERT"]}]`)
	merged, err := mergeRuleSection(base, dynamic, "tables")
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 2 {
		t.Fatalf("merged rule count = %d, want 2", len(merged))
	}
	var first map[string]any
	if err := json.Unmarshal(merged[0], &first); err != nil {
		t.Fatal(err)
	}
	if first["table"] != "(?i)^orders$" {
		t.Fatalf("dynamic rule was shadowed by static rule: %#v", first)
	}
}

func TestTrinoPrivilegesMapsDropToOwnership(t *testing.T) {
	got := trinoPrivileges([]domain.DataPermissionAction{
		domain.DataPermissionActionSelect,
		domain.DataPermissionActionDrop,
		domain.DataPermissionActionDrop,
		domain.DataPermissionActionUpdate,
		domain.DataPermissionActionDelete,
	})
	want := []string{"DELETE", "OWNERSHIP", "SELECT", "UPDATE"}
	if len(got) != len(want) {
		t.Fatalf("privilege count = %d, want %d (%v)", len(got), len(want), want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("privilege[%d] = %q, want %q", index, got[index], want[index])
		}
	}
}

func TestGlobRegexConvertsPermissionPatternsToTrinoRegex(t *testing.T) {
	pattern := globRegex("ods_*")
	if pattern != `(?i)^ods_.*$` {
		t.Fatalf("globRegex() = %q, want %q", pattern, `(?i)^ods_.*$`)
	}
}

func TestTrinoPrincipalIsTenantScoped(t *testing.T) {
	user := domain.AppUser{Username: "alice", GlobalRole: domain.GlobalRoleUser}
	left := trinoPrincipalForUser(user, "tenant-left", "admin")
	right := trinoPrincipalForUser(user, "tenant-right", "admin")
	if left.Username != "alice@tenant-left" || right.Username != "alice@tenant-right" {
		t.Fatalf("tenant principals = %q and %q", left.Username, right.Username)
	}
}

func TestTrinoPrincipalDoesNotTreatRegularAdminNameAsSuperAdmin(t *testing.T) {
	user := domain.AppUser{Username: "admin", GlobalRole: domain.GlobalRoleUser}
	principal := trinoPrincipalForUser(user, "tenant-a", "admin")
	if principal.Admin || principal.Username != "admin@tenant-a" {
		t.Fatalf("regular admin user principal = %+v", principal)
	}
}

func TestPrincipalHasPrivilegesRequiresAnEffectiveTableRule(t *testing.T) {
	principal := trinoAccessPrincipal{
		Username: "alice@tenant-a",
		Rules: []domain.DataPermissionRule{{
			Database: "ods",
			Table:    "orders",
			Actions:  []domain.DataPermissionAction{domain.DataPermissionActionSelect},
		}},
	}
	if !principalHasPrivileges(principal) {
		t.Fatal("expected select rule to be effective")
	}

	principal.Rules = []domain.DataPermissionRule{{
		Database: "ods",
		Table:    "orders",
		Actions:  []domain.DataPermissionAction{},
	}}
	if principalHasPrivileges(principal) {
		t.Fatal("expected empty action set to remain denied")
	}
}

func TestMergeRuleSectionKeepsDynamicSpecificRulesBeforeTheirDeny(t *testing.T) {
	base := []byte(`[{"catalog":".*","schema":".*","table":".*","privileges":["SELECT"]}]`)
	dynamic := []byte(`[
  {"user":"alice@tenant-a","catalog":"lakehouse","schema":"(?i)^ods$","table":"(?i)^orders$","privileges":["SELECT"]},
  {"user":"alice@tenant-a","catalog":"lakehouse","schema":".*","table":".*","privileges":[]}
]`)
	merged, err := mergeRuleSection(base, dynamic, "tables")
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 3 {
		t.Fatalf("merged rule count = %d, want 3", len(merged))
	}
	var specific, deny map[string]any
	if err := json.Unmarshal(merged[0], &specific); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(merged[1], &deny); err != nil {
		t.Fatal(err)
	}
	denyPrivileges, ok := deny["privileges"].([]any)
	if specific["table"] != "(?i)^orders$" || !ok || len(denyPrivileges) != 0 {
		t.Fatalf("dynamic rules were not ordered specific-before-deny: %#v", merged)
	}
}

func TestTrinoColumnsAndFilterCompileToNativeRuleFields(t *testing.T) {
	allow := false
	rule := trinoTableRule{
		User:              "alice@tenant-a",
		Catalog:           "lakehouse",
		Schema:            "(?i)^ods$",
		Table:             "(?i)^orders$",
		Privileges:        []string{"SELECT"},
		Filter:            "tenant_id = current_user",
		FilterEnvironment: &trinoAccessEnvironment{User: "policy-reader"},
		Columns: []trinoColumnConstraint{
			{Name: "secret", Allow: &allow},
			{Name: "email", Mask: "substr(email, 1, 2) || '***'", MaskEnvironment: &trinoAccessEnvironment{User: "mask-reader"}},
		},
	}
	encoded, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(encoded, &document); err != nil {
		t.Fatal(err)
	}
	if document["filter"] != rule.Filter || document["filter_environment"].(map[string]any)["user"] != "policy-reader" {
		t.Fatalf("filter fields = %#v", document)
	}
	columns, ok := document["columns"].([]any)
	if !ok || len(columns) != 2 {
		t.Fatalf("columns = %#v", document["columns"])
	}
	if columns[0].(map[string]any)["allow"] != false {
		t.Fatalf("hidden column allow = %#v", columns[0])
	}
	if columns[1].(map[string]any)["mask_environment"].(map[string]any)["user"] != "mask-reader" {
		t.Fatalf("mask environment = %#v", columns[1])
	}
}

func TestMergeAndOrderTrinoTableRulesPreservesColumnConstraints(t *testing.T) {
	allow := false
	rules := mergeAndOrderTrinoTableRules([]trinoTableRule{
		{User: "alice", Catalog: "lakehouse", Schema: "ods", Table: "orders", Privileges: []string{"SELECT"}, Columns: []trinoColumnConstraint{{Name: "secret", Allow: &allow}}},
		{User: "alice", Catalog: "lakehouse", Schema: "ods", Table: "orders", Privileges: []string{"UPDATE"}, Filter: "tenant_id = 1", Columns: []trinoColumnConstraint{{Name: "email", Mask: "'masked'"}}},
	})
	if len(rules) != 1 {
		t.Fatalf("merged rule count = %d", len(rules))
	}
	if len(rules[0].Privileges) != 2 || rules[0].Filter != "" || len(rules[0].Columns) != 2 {
		t.Fatalf("merged rule = %#v", rules[0])
	}
}

func TestMergeAndOrderTrinoTableRulesUnionsFiltersAndKeepsRestrictiveColumns(t *testing.T) {
	allow := false
	rules := mergeAndOrderTrinoTableRules([]trinoTableRule{
		{User: "alice", Catalog: "lakehouse", Schema: "ods", Table: "orders", Privileges: []string{"SELECT"}, Filter: "tenant_id = 'a'", Columns: []trinoColumnConstraint{{Name: "email", Mask: "substr(email, 1, 2) || '***'"}}},
		{User: "alice", Catalog: "lakehouse", Schema: "ods", Table: "orders", Privileges: []string{"SELECT"}, Filter: "tenant_id = 'b'", Columns: []trinoColumnConstraint{{Name: "email", Allow: &allow}}},
	})
	if len(rules) != 1 {
		t.Fatalf("merged rule count = %d", len(rules))
	}
	if rules[0].Filter != "(tenant_id = 'a') OR (tenant_id = 'b')" {
		t.Fatalf("merged filter = %q", rules[0].Filter)
	}
	if len(rules[0].Columns) != 1 || rules[0].Columns[0].Allow == nil || *rules[0].Columns[0].Allow {
		t.Fatalf("hidden column was not kept restrictive: %#v", rules[0].Columns)
	}
}
