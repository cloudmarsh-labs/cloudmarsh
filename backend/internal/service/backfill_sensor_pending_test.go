package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestIsBackfillSensorPendingEventStale(t *testing.T) {
	now := time.Date(2026, 6, 29, 12, 0, 0, 0, time.Local)

	testCases := []struct {
		name  string
		event domain.BackfillSensorEvent
		want  bool
	}{
		{
			name: "non pending status is ignored",
			event: domain.BackfillSensorEvent{
				Status:    domain.BackfillSensorEventStatusFailed,
				UpdatedAt: now.Add(-2 * backfillSensorPendingRetryAfter),
			},
			want: false,
		},
		{
			name: "fresh pending event is not stale",
			event: domain.BackfillSensorEvent{
				Status:    domain.BackfillSensorEventStatusPending,
				UpdatedAt: now.Add(-backfillSensorPendingRetryAfter + time.Second),
			},
			want: false,
		},
		{
			name: "pending event retries after timeout from updated at",
			event: domain.BackfillSensorEvent{
				Status:    domain.BackfillSensorEventStatusPending,
				UpdatedAt: now.Add(-backfillSensorPendingRetryAfter),
			},
			want: true,
		},
		{
			name: "pending event falls back to created at",
			event: domain.BackfillSensorEvent{
				Status:    domain.BackfillSensorEventStatusPending,
				CreatedAt: now.Add(-backfillSensorPendingRetryAfter - time.Second),
			},
			want: true,
		},
		{
			name: "pending event with no timestamps is stale",
			event: domain.BackfillSensorEvent{
				Status: domain.BackfillSensorEventStatusPending,
			},
			want: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isBackfillSensorPendingEventStale(tc.event, now); got != tc.want {
				t.Fatalf("isBackfillSensorPendingEventStale(%#v, %s) = %v, want %v", tc.event, now.Format(time.RFC3339), got, tc.want)
			}
		})
	}
}

func TestShouldRetryBackfillSensorEvent(t *testing.T) {
	now := time.Date(2026, 6, 29, 12, 0, 0, 0, time.Local)

	testCases := []struct {
		name  string
		event domain.BackfillSensorEvent
		want  bool
	}{
		{
			name:  "failed event retries",
			event: domain.BackfillSensorEvent{Status: domain.BackfillSensorEventStatusFailed},
			want:  true,
		},
		{
			name: "fresh pending event does not retry yet",
			event: domain.BackfillSensorEvent{
				Status:    domain.BackfillSensorEventStatusPending,
				UpdatedAt: now.Add(-backfillSensorPendingRetryAfter + time.Second),
			},
			want: false,
		},
		{
			name: "stale pending event retries",
			event: domain.BackfillSensorEvent{
				Status:    domain.BackfillSensorEventStatusPending,
				UpdatedAt: now.Add(-backfillSensorPendingRetryAfter),
			},
			want: true,
		},
		{
			name: "pending event with run id waits for reconciler",
			event: domain.BackfillSensorEvent{
				Status:    domain.BackfillSensorEventStatusPending,
				RunID:     "bstrun-running",
				UpdatedAt: now.Add(-2 * backfillSensorPendingRetryAfter),
			},
			want: false,
		},
		{
			name:  "triggered event does not retry",
			event: domain.BackfillSensorEvent{Status: domain.BackfillSensorEventStatusTriggered},
			want:  false,
		},
		{
			name:  "skipped event does not retry",
			event: domain.BackfillSensorEvent{Status: domain.BackfillSensorEventStatusSkipped},
			want:  false,
		},
		{
			name:  "unknown status does not retry",
			event: domain.BackfillSensorEvent{Status: domain.BackfillSensorEventStatus("unknown")},
			want:  false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldRetryBackfillSensorEvent(tc.event, now); got != tc.want {
				t.Fatalf("shouldRetryBackfillSensorEvent(%#v, %s) = %v, want %v", tc.event, now.Format(time.RFC3339), got, tc.want)
			}
		})
	}
}

func TestShouldAdvanceBackfillSensorOffset(t *testing.T) {
	testCases := []struct {
		name              string
		failedCount       int
		freshPendingCount int
		claimHeld         bool
		want              bool
	}{
		{
			name:              "advances when no failures no pending and claim held",
			failedCount:       0,
			freshPendingCount: 0,
			claimHeld:         true,
			want:              true,
		},
		{
			name:              "does not advance when claim lost",
			failedCount:       0,
			freshPendingCount: 0,
			claimHeld:         false,
			want:              false,
		},
		{
			name:              "does not advance when failed buckets exist",
			failedCount:       1,
			freshPendingCount: 0,
			claimHeld:         true,
			want:              false,
		},
		{
			name:              "does not advance when fresh pending buckets exist",
			failedCount:       0,
			freshPendingCount: 1,
			claimHeld:         true,
			want:              false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldAdvanceBackfillSensorOffset(tc.failedCount, tc.freshPendingCount, tc.claimHeld); got != tc.want {
				t.Fatalf(
					"shouldAdvanceBackfillSensorOffset(%d, %d, %v) = %v, want %v",
					tc.failedCount,
					tc.freshPendingCount,
					tc.claimHeld,
					got,
					tc.want,
				)
			}
		})
	}
}
