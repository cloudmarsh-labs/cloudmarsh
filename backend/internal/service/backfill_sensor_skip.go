package service

import "fmt"

type backfillSkippedSnapshotError struct {
	SnapshotID string
	Reason     string
}

func (e *backfillSkippedSnapshotError) Error() string {
	if e == nil {
		return ""
	}
	return e.Reason
}

func (e *backfillSkippedSnapshotError) SummaryNote() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("snapshot=%s，%s", valueOrDefault(e.SnapshotID, "latest"), e.Reason)
}

func newBackfillSkippedSnapshotError(snapshotID string, reason string) error {
	return &backfillSkippedSnapshotError{
		SnapshotID: snapshotID,
		Reason:     reason,
	}
}
