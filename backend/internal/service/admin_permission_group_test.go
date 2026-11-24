package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestNormalizePermissionGroupInputTrimsAndDeduplicates(t *testing.T) {
	group, err := normalizePermissionGroupInput(" tenant-growth ", CreatePermissionGroupInput{
		Name:        "  growth readers  ",
		Description: "  read-only access ",
		Rules: []DataPermissionRule{
			{
				Database: " analytics ",
				Table:    " orders ",
				Actions:  []string{" SELECT ", "select", "insert"},
			},
		},
	})
	if err != nil {
		t.Fatalf("normalizePermissionGroupInput() error = %v", err)
	}
	if group.TenantID != "tenant-growth" || group.Name != "growth readers" || group.Description != "read-only access" {
		t.Fatalf("normalized group = %#v", group)
	}
	if len(group.Rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(group.Rules))
	}
	rule := group.Rules[0]
	if rule.Database != "analytics" || rule.Table != "orders" {
		t.Fatalf("normalized rule = %#v", rule)
	}
	if got := strings.Join([]string{string(rule.Actions[0]), string(rule.Actions[1])}, ","); got != "select,insert" {
		t.Fatalf("normalized actions = %q, want select,insert", got)
	}
	if rule.ID == "" || group.ID == "" {
		t.Fatal("normalized group and rule IDs must be generated")
	}
}

func TestNormalizePermissionGroupInputRejectsInvalidRules(t *testing.T) {
	tests := []struct {
		name     string
		tenantID string
		input    CreatePermissionGroupInput
		want     string
	}{
		{
			name:     "missing tenant",
			tenantID: "",
			input: CreatePermissionGroupInput{
				Name:  "readers",
				Rules: []DataPermissionRule{{Database: "analytics", Table: "orders", Actions: []string{"select"}}},
			},
			want: "权限组必须归属租户",
		},
		{
			name:     "missing rules",
			tenantID: "tenant-growth",
			input:    CreatePermissionGroupInput{TenantID: "tenant-growth", Name: "readers"},
			want:     "权限组至少需要一条库表规则",
		},
		{
			name:     "missing database or table",
			tenantID: "tenant-growth",
			input: CreatePermissionGroupInput{
				TenantID: "tenant-growth",
				Name:     "readers",
				Rules:    []DataPermissionRule{{Database: "analytics", Actions: []string{"select"}}},
			},
			want: "权限规则缺少 database 或 table",
		},
		{
			name:     "invalid action",
			tenantID: "tenant-growth",
			input: CreatePermissionGroupInput{
				TenantID: "tenant-growth",
				Name:     "readers",
				Rules:    []DataPermissionRule{{Database: "analytics", Table: "orders", Actions: []string{"truncate"}}},
			},
			want: "不支持的权限操作: truncate",
		},
		{
			name:     "empty actions",
			tenantID: "tenant-growth",
			input: CreatePermissionGroupInput{
				TenantID: "tenant-growth",
				Name:     "readers",
				Rules:    []DataPermissionRule{{Database: "analytics", Table: "orders"}},
			},
			want: "权限规则至少需要一个操作",
		},
		{
			name:     "duplicate table rule",
			tenantID: "tenant-growth",
			input: CreatePermissionGroupInput{
				TenantID: "tenant-growth",
				Name:     "readers",
				Rules: []DataPermissionRule{
					{Database: "analytics", Table: "orders", Actions: []string{"select"}},
					{Database: "analytics", Table: "orders", Actions: []string{"insert"}},
				},
			},
			want: "权限组不能重复配置同一库表",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := normalizePermissionGroupInput(tt.tenantID, tt.input)
			if err == nil || err.Error() != tt.want {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestNormalizePermissionGroupInputPreservesRowAndColumnPolicies(t *testing.T) {
	hidden := false
	group, err := normalizePermissionGroupInput("tenant-growth", CreatePermissionGroupInput{
		Name: "restricted readers",
		Rules: []DataPermissionRule{{
			Database: " ods ", Table: " orders ", Actions: []string{"select"},
			Filter: " tenant_id = current_user ",
			FilterEnvironment: &domain.DataPermissionEnvironment{User: " policy-user "},
			Columns: []domain.DataPermissionColumn{
				{Name: " secret ", Allow: &hidden},
				{Name: " email ", Mask: " substr(email, 1, 2) || '***' ", MaskEnvironment: &domain.DataPermissionEnvironment{User: " mask-user "}},
			},
		}},
	})
	if err != nil {
		t.Fatalf("normalizePermissionGroupInput() error = %v", err)
	}
	rule := group.Rules[0]
	if rule.Filter != "tenant_id = current_user" || rule.FilterEnvironment == nil || rule.FilterEnvironment.User != "policy-user" {
		t.Fatalf("normalized row policy = %#v", rule)
	}
	if len(rule.Columns) != 2 || rule.Columns[0].Name != "secret" || rule.Columns[0].Allow == nil || *rule.Columns[0].Allow {
		t.Fatalf("normalized hidden column = %#v", rule.Columns)
	}
	if rule.Columns[1].Mask != "substr(email, 1, 2) || '***'" || rule.Columns[1].MaskEnvironment == nil || rule.Columns[1].MaskEnvironment.User != "mask-user" {
		t.Fatalf("normalized mask column = %#v", rule.Columns[1])
	}
}

func TestNormalizePermissionGroupInputRejectsHiddenAndMaskedColumn(t *testing.T) {
	hidden := false
	_, err := normalizePermissionGroupInput("tenant-growth", CreatePermissionGroupInput{
		Name: "invalid",
		Rules: []DataPermissionRule{{
			Database: "ods", Table: "orders", Actions: []string{"select"},
			Columns: []domain.DataPermissionColumn{{Name: "email", Allow: &hidden, Mask: "'***'"}},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "不能同时隐藏和脱敏") {
		t.Fatalf("error = %v, want hidden/mask conflict", err)
	}
}
