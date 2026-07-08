package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestRenderArtifactPreviewVariables(t *testing.T) {
	preview := domain.ArtifactPreview{
		SQL: "SELECT '${backfill_time}', '{{latest_time}}', '${missing}'",
		AdditionalFiles: map[string]string{
			"statements.sql": "WHERE dt >= '${backfill_time}' AND dt < '${latest_time}'",
		},
	}

	rendered := renderArtifactPreviewVariables(preview, map[string]string{
		" backfill_time ": "2026-07-07 13:00:00",
		"latest_time":     "2026-07-07 16:00:00",
	})

	if rendered.SQL != "SELECT '2026-07-07 13:00:00', '2026-07-07 16:00:00', '${missing}'" {
		t.Fatalf("rendered SQL = %q", rendered.SQL)
	}
	if rendered.AdditionalFiles["statements.sql"] != "WHERE dt >= '2026-07-07 13:00:00' AND dt < '2026-07-07 16:00:00'" {
		t.Fatalf("rendered additional file = %q", rendered.AdditionalFiles["statements.sql"])
	}
	if preview.AdditionalFiles["statements.sql"] == rendered.AdditionalFiles["statements.sql"] {
		t.Fatal("renderArtifactPreviewVariables() should not mutate the input additional file map")
	}
}
