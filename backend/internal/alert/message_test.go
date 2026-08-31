package alert

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
)

func TestAlertTimeUsesConfiguredTimeZone(t *testing.T) {
	service := NewService(config.Config{AppTimeZone: "Asia/Shanghai"})
	utc := time.Date(2026, 8, 26, 15, 32, 49, 0, time.UTC)

	if got, want := formatAlertTime(service.alertTime(utc)), "2026-08-26 23:32:49"; got != want {
		t.Fatalf("formatAlertTime() = %q, want %q", got, want)
	}
}
