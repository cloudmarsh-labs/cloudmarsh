package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) commitAccelerationCursor(ctx context.Context, job domain.SyncJob) error {
	if !isAccelerationJob(job) || job.SyncMode != domain.SyncModeIncremental || !job.Incremental.Enabled {
		return nil
	}
	run, err := s.store.GetLatestJobRunForJob(job.ID)
	if err != nil || run == nil || run.Status != domain.JobRunStatusSuccess {
		return err
	}
	if strings.TrimSpace(job.Incremental.CursorRunID) == strings.TrimSpace(run.ID) {
		return nil
	}
	if !job.UpdatedAt.IsZero() && job.UpdatedAt.After(run.TriggeredAt) {
		return nil
	}

	target, _, structure, err := s.loadAccelerationTemplateInputs(job.TenantID, job)
	if err != nil {
		return err
	}
	cursorColumns, err := accelerationCursorColumns(job, structure.Columns)
	if err != nil {
		return err
	}
	values, err := loadAccelerationCursor(ctx, target, job, cursorColumns)
	if err != nil {
		return err
	}
	if len(values) == 0 {
		return nil
	}
	return s.store.CommitJobIncrementalCursor(job, run.ID, values)
}

func loadAccelerationCursor(
	ctx context.Context,
	target domain.SourceInstance,
	job domain.SyncJob,
	columns []domain.SourceColumn,
) ([]string, error) {
	if len(columns) == 0 {
		return nil, nil
	}
	selects := make([]string, 0, len(columns))
	order := make([]string, 0, len(columns))
	for _, column := range columns {
		selects = append(selects, accelerationCursorStringExpression(column))
		order = append(order, quoteColumn(column.Name)+" DESC")
	}
	query := fmt.Sprintf(
		"SELECT %s FROM %s.%s ORDER BY %s LIMIT 1",
		strings.Join(selects, ", "),
		quoteColumn(job.TargetDatabase),
		quoteColumn(job.TargetTable),
		strings.Join(order, ", "),
	)

	values := make([]string, len(columns))
	destinations := make([]any, len(columns))
	for index := range values {
		destinations[index] = &values[index]
	}
	client := newClickHouseSQLClient(target, job.TargetDatabase)
	err := client.QueryRow(ctx, query, func(row *sql.Row) error {
		return row.Scan(destinations...)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 ClickHouse 增量游标失败: %w", err)
	}
	return values, nil
}

func accelerationCursorStringExpression(column domain.SourceColumn) string {
	ref := quoteColumn(column.Name)
	normalized := normalizeAccelerationIcebergType(column.DataType)
	switch {
	case normalized == "date":
		return fmt.Sprintf("formatDateTime(%s, '%%F')", ref)
	case normalized == "time" || strings.HasPrefix(normalized, "time("):
		return fmt.Sprintf("formatDateTime(%s, '%%T.%%f')", ref)
	case strings.HasPrefix(normalized, "timestamp") || normalized == "datetime" || strings.HasPrefix(normalized, "timestamptz"):
		return fmt.Sprintf("formatDateTime(%s, '%%F %%T.%%f')", ref)
	case normalized == "boolean" || normalized == "bool":
		return "toString(toUInt8(" + ref + "))"
	default:
		return "toString(" + ref + ")"
	}
}

func (s *JobService) ReconcileAccelerationRunEvent(ctx context.Context, job domain.SyncJob) error {
	if !isAccelerationJob(job) {
		return nil
	}
	latest, err := s.store.GetJobForRunSync(job.ID)
	if err != nil || latest == nil {
		return err
	}
	commitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return s.commitAccelerationCursor(commitCtx, *latest)
}
