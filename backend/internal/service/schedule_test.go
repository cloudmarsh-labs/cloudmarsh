package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestValidateScheduleAcceptsKubernetesCronJobExpressions(t *testing.T) {
	cases := []string{
		"*/30 * * * *",
		"0 * * * *",
		"0 0 * * *",
		"@hourly",
	}

	for _, cron := range cases {
		if err := validateSchedule(domain.ScheduleSpec{Enabled: true, Cron: cron}); err != nil {
			t.Fatalf("validateSchedule(%q) returned error: %v", cron, err)
		}
	}
}

func TestValidateScheduleRejectsQuartzCronExpressions(t *testing.T) {
	cases := []string{
		"0 0/30 * * * ?",
		"0 */30 * * * *",
		"@every 30m",
	}

	for _, cron := range cases {
		if err := validateSchedule(domain.ScheduleSpec{Enabled: true, Cron: cron}); err == nil {
			t.Fatalf("validateSchedule(%q) returned nil, want error", cron)
		}
	}
}
