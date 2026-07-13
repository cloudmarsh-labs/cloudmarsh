package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestBuildCanonicalBackfillRuntimeVariables(t *testing.T) {
	originalLocation := currentBackfillTimeLocation()
	t.Cleanup(func() { configureBackfillTimeLocation(originalLocation.String()) })
	configureBackfillTimeLocation("Asia/Shanghai")
	latest := time.Date(2026, 7, 11, 9, 8, 7, 0, time.FixedZone("CST", 8*60*60))
	execution := time.Date(2026, 7, 11, 9, 9, 10, 0, time.FixedZone("CST", 8*60*60))
	variables, err := buildCanonicalBackfillRuntimeVariables(
		domain.BackfillSensorGranularityDay,
		"2026-07-01",
		latest,
		execution,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"backfill_time":  "2026-07-01 00:00:00",
		"latest_time":    "2026-07-11 09:08:07",
		"last_fill_time": "2026-06-30 00:00:00",
		"window_start":   "2026-07-01 00:00:00",
		"window_end":     "2026-07-02 00:00:00",
	}
	if len(variables) != len(want) {
		t.Fatalf("variables = %#v, want exactly five variables", variables)
	}
	for key, expected := range want {
		if variables[key] != expected {
			t.Fatalf("variables[%q] = %q, want %q", key, variables[key], expected)
		}
	}
}

func TestBuildManualBackfillRuntimeVariablesUsesProvidedLocation(t *testing.T) {
	location, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	latest := time.Date(2026, 7, 7, 16, 30, 15, 0, time.UTC)
	variables, err := buildManualBackfillRuntimeVariables(
		domain.ManualBackfillGranularityDay,
		"2026-07-07",
		latest,
		location,
	)
	if err != nil {
		t.Fatal(err)
	}
	if variables["backfill_time"] != "2026-07-07 00:00:00" {
		t.Fatalf("backfill_time = %q", variables["backfill_time"])
	}
	if variables["latest_time"] != "2026-07-08 01:30:15" {
		t.Fatalf("latest_time = %q", variables["latest_time"])
	}
	if variables["last_fill_time"] != "2026-07-06 00:00:00" {
		t.Fatalf("last_fill_time = %q", variables["last_fill_time"])
	}
	if variables["window_start"] != "2026-07-07 00:00:00" {
		t.Fatalf("window_start = %q", variables["window_start"])
	}
	if variables["window_end"] != "2026-07-08 00:00:00" {
		t.Fatalf("window_end = %q", variables["window_end"])
	}
	if len(variables) != 5 {
		t.Fatalf("variables = %#v, want exactly five variables", variables)
	}
}

func TestBuildManualBackfillRuntimeVariablesDefaultsToLatestWindow(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	latest := time.Date(2026, 7, 11, 17, 45, 30, 0, location)
	variables, err := buildManualBackfillRuntimeVariables(
		domain.ManualBackfillGranularityHour,
		"",
		latest,
		location,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"backfill_time":  "2026-07-11 17:00:00",
		"latest_time":    "2026-07-11 17:45:30",
		"last_fill_time": "2026-07-11 16:00:00",
		"window_start":   "2026-07-11 17:00:00",
		"window_end":     "2026-07-11 18:00:00",
	}
	if len(variables) != len(want) {
		t.Fatalf("variables = %#v, want exactly five variables", variables)
	}
	for key, expected := range want {
		if variables[key] != expected {
			t.Fatalf("variables[%q] = %q, want %q", key, variables[key], expected)
		}
	}
}

func TestBuildManualBackfillRuntimeVariablesUsesCalendarMonthWindow(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	variables, err := buildManualBackfillRuntimeVariables(
		domain.ManualBackfillGranularityMonth,
		"2026-02",
		time.Date(2026, 7, 11, 17, 45, 30, 0, location),
		location,
	)
	if err != nil {
		t.Fatal(err)
	}
	if variables["window_start"] != "2026-02-01 00:00:00" ||
		variables["window_end"] != "2026-03-01 00:00:00" {
		t.Fatalf("month window = [%q, %q)", variables["window_start"], variables["window_end"])
	}
	if variables["backfill_time"] != "2026-02-01 00:00:00" {
		t.Fatalf("backfill_time = %q", variables["backfill_time"])
	}
}
