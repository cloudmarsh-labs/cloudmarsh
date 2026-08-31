package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestNormalizeCDCYAMLCDCConfigKeepsServerID(t *testing.T) {
	config := normalizeCDCYAMLCDCConfig(domain.CDCConfig{
		StartupMode: domain.CDCStartupModeInitial,
		ServerID:    " 6200-6299 ",
	})

	if config.ServerID != "6200-6299" {
		t.Fatalf("ServerID = %q, want %q", config.ServerID, "6200-6299")
	}
}
