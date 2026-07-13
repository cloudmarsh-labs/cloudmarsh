package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestExpandManualBackfillRange(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		start       string
		end         string
		granularity domain.ManualBackfillGranularity
		want        []string
	}{
		{
			name:        "day leap boundary",
			start:       "2028-02-28",
			end:         "2028-03-01",
			granularity: domain.ManualBackfillGranularityDay,
			want:        []string{"2028-02-28", "2028-02-29", "2028-03-01"},
		},
		{
			name:        "month year boundary",
			start:       "2026-11",
			end:         "2027-01",
			granularity: domain.ManualBackfillGranularityMonth,
			want:        []string{"2026-11", "2026-12", "2027-01"},
		},
		{
			name:        "hour boundary",
			start:       "2026-07-01 22:00:00",
			end:         "2026-07-02 00:00:00",
			granularity: domain.ManualBackfillGranularityHour,
			want:        []string{"2026-07-01 22:00:00", "2026-07-01 23:00:00", "2026-07-02 00:00:00"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := expandManualBackfillRange(test.start, test.end, test.granularity, location)
			if err != nil {
				t.Fatalf("expandManualBackfillRange() error = %v", err)
			}
			if len(got) != len(test.want) {
				t.Fatalf("len(got) = %d, want %d: %#v", len(got), len(test.want), got)
			}
			for index := range got {
				if got[index] != test.want[index] {
					t.Fatalf("got[%d] = %q, want %q", index, got[index], test.want[index])
				}
			}
		})
	}
}

func TestExpandManualBackfillValuesDefaultsToFrozenLatest(t *testing.T) {
	location, _ := time.LoadLocation("Asia/Shanghai")
	latest := time.Date(2026, 7, 11, 17, 45, 30, 0, location)
	values, err := expandManualBackfillValues(ManualBackfillSubmitInput{
		SelectionMode: domain.ManualBackfillSelectionSpecific,
		Granularity:   domain.ManualBackfillGranularityHour,
	}, location, latest)
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 1 || values[0] != "2026-07-11 17:00:00" {
		t.Fatalf("values = %#v", values)
	}
}

func TestExpandManualBackfillRangeEnforcesInstanceLimit(t *testing.T) {
	location, _ := time.LoadLocation("Asia/Shanghai")
	values, err := expandManualBackfillRange(
		"2026-07-01 00:00:00",
		"2026-07-02 06:00:00",
		domain.ManualBackfillGranularityHour,
		location,
	)
	if err != nil || len(values) != manualBackfillMaxInstances {
		t.Fatalf("31-value range = (%d, %v), want (31, nil)", len(values), err)
	}
	if _, err := expandManualBackfillRange(
		"2026-07-01 00:00:00",
		"2026-07-02 07:00:00",
		domain.ManualBackfillGranularityHour,
		location,
	); err == nil {
		t.Fatal("32-value range error = nil")
	}
}

func TestCanonicalManualBackfillSpecificValuesDeduplicatesCanonicalValues(t *testing.T) {
	location, _ := time.LoadLocation("Asia/Shanghai")
	values, err := canonicalManualBackfillSpecificValues(
		[]string{"2026-07-01", " 2026-07-01 ", "2026-06-30"},
		domain.ManualBackfillGranularityDay,
		location,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values[0] != "2026-07-01" || values[1] != "2026-06-30" {
		t.Fatalf("values = %#v", values)
	}
}

func TestManualBackfillRangeLabelShowsSinglePartitionValue(t *testing.T) {
	got := manualBackfillRangeLabel(
		domain.ManualBackfillSelectionSpecific,
		[]string{"2026-07-11"},
	)
	if got != "2026-07-11" {
		t.Fatalf("manualBackfillRangeLabel() = %q, want %q", got, "2026-07-11")
	}
}
