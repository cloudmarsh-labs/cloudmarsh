package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const (
	runtimeLogArchiveCaptureWindow = 10 * time.Minute
	runtimeLogArchiveMaxBytes      = 4 * 1024 * 1024
	runtimeLogArchiveEncoding      = "gzip"
)

type runtimeLogArchiveStore interface {
	GetLatestJobRunForJob(jobID string) (*domain.JobRun, error)
	GetJobRuntimeLog(tenantID, jobID string) (*domain.JobRuntimeLog, error)
	SaveJobRuntimeLog(archived domain.JobRuntimeLog) (domain.JobRuntimeLog, error)
}

type runtimeLogCollector interface {
	RuntimeLogs(ctx context.Context, resources domain.ArtifactResources) (domain.RuntimeLogSnapshot, error)
	ObserveFlinkDeploymentJob(ctx context.Context, namespace, deploymentName string) (*FlinkObservedJob, error)
}

type RuntimeLogArchiveService struct {
	store     runtimeLogArchiveStore
	collector runtimeLogCollector
	inFlight  sync.Map
	completed sync.Map
}

func NewRuntimeLogArchiveService(store runtimeLogArchiveStore, collector runtimeLogCollector) *RuntimeLogArchiveService {
	return &RuntimeLogArchiveService{store: store, collector: collector}
}

func (s *RuntimeLogArchiveService) Archive(
	ctx context.Context,
	job domain.SyncJob,
	run domain.JobRun,
	resources domain.ArtifactResources,
) error {
	if s == nil || s.store == nil || s.collector == nil || !runtimeLogArchiveEligible(run, time.Now()) {
		return nil
	}
	if s.Archived(run.ID) {
		return nil
	}
	if _, loaded := s.inFlight.LoadOrStore(run.ID, struct{}{}); loaded {
		return nil
	}
	defer s.inFlight.Delete(run.ID)

	latest, err := s.store.GetLatestJobRunForJob(job.ID)
	if err != nil {
		return err
	}
	if latest == nil || latest.ID != run.ID || !runtimeLogArchiveTerminalStatus(latest.Status) {
		return nil
	}

	existing, err := s.store.GetJobRuntimeLog(job.TenantID, job.ID)
	if err != nil {
		return err
	}
	if existing != nil && existing.JobRunID == run.ID {
		s.completed.Store(run.ID, struct{}{})
		return nil
	}

	observed, observeErr := s.collector.ObserveFlinkDeploymentJob(
		ctx,
		resources.Namespace,
		resources.FlinkDeploymentName,
	)
	if observeErr == nil && observed != nil && strings.TrimSpace(run.FlinkJobID) != "" &&
		strings.TrimSpace(observed.JobID) != "" && strings.TrimSpace(observed.JobID) != strings.TrimSpace(run.FlinkJobID) {
		return nil
	}

	snapshot, err := s.collector.RuntimeLogs(ctx, resources)
	if err != nil {
		return err
	}
	content, sourceBytes, truncated := boundedRuntimeLogContent(snapshot.Content)
	compressed, err := compressRuntimeLog(content)
	if err != nil {
		return err
	}
	collectedAt := snapshot.CollectedAt
	if collectedAt.IsZero() {
		collectedAt = time.Now()
	}

	_, err = s.store.SaveJobRuntimeLog(domain.JobRuntimeLog{
		JobID:           job.ID,
		JobRunID:        run.ID,
		TenantID:        job.TenantID,
		ResourceScope:   job.ResourceScope,
		RunStatus:       run.Status,
		RunTriggeredAt:  run.TriggeredAt,
		FlinkJobID:      run.FlinkJobID,
		PodName:         snapshot.PodName,
		Container:       snapshot.Container,
		Content:         compressed,
		ContentEncoding: runtimeLogArchiveEncoding,
		SourceBytes:     sourceBytes,
		StoredBytes:     int64(len(content)),
		Truncated:       truncated,
		CollectedAt:     collectedAt,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	})
	if err == nil {
		s.completed.Store(run.ID, struct{}{})
	}
	return err
}

func (s *RuntimeLogArchiveService) Archived(runID string) bool {
	if s == nil || strings.TrimSpace(runID) == "" {
		return false
	}
	_, exists := s.completed.Load(runID)
	return exists
}

func (s *RuntimeLogArchiveService) LatestSnapshot(tenantID, jobID string) (*domain.RuntimeLogSnapshot, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}
	latest, err := s.store.GetLatestJobRunForJob(jobID)
	if err != nil || latest == nil || isActiveRunStatus(latest.Status) {
		return nil, err
	}
	archived, err := s.store.GetJobRuntimeLog(tenantID, jobID)
	if err != nil || archived == nil {
		return nil, err
	}
	if latest.Status != domain.JobRunStatusOffline && archived.JobRunID != latest.ID {
		return nil, nil
	}

	content, err := decodeRuntimeLog(archived.Content, archived.ContentEncoding)
	if err != nil {
		return nil, err
	}
	return &domain.RuntimeLogSnapshot{
		PodName:     archived.PodName,
		Container:   archived.Container,
		Content:     content,
		CollectedAt: archived.CollectedAt,
	}, nil
}

func runtimeLogArchiveEligible(run domain.JobRun, now time.Time) bool {
	if strings.TrimSpace(run.ID) == "" || strings.TrimSpace(run.JobID) == "" ||
		strings.TrimSpace(run.FlinkJobID) == "" || !runtimeLogArchiveTerminalStatus(run.Status) {
		return false
	}
	finishedAt := run.UpdatedAt
	if run.FinishedAt != nil && !run.FinishedAt.IsZero() {
		finishedAt = *run.FinishedAt
	}
	if finishedAt.IsZero() || finishedAt.After(now) {
		return true
	}
	return now.Sub(finishedAt) <= runtimeLogArchiveCaptureWindow
}

func runtimeLogArchiveTerminalStatus(status domain.JobRunStatus) bool {
	return status == domain.JobRunStatusSuccess ||
		status == domain.JobRunStatusFailed ||
		status == domain.JobRunStatusCanceled
}

func boundedRuntimeLogContent(content string) (string, int64, bool) {
	content = strings.ToValidUTF8(content, "?")
	sourceBytes := int64(len(content))
	if len(content) <= runtimeLogArchiveMaxBytes {
		return content, sourceBytes, false
	}
	const prefix = "[runtime log archive truncated; only the final 4 MiB is retained]\n"
	tail := strings.ToValidUTF8(content[len(content)-runtimeLogArchiveMaxBytes:], "?")
	return prefix + tail, sourceBytes, true
}

func compressRuntimeLog(content string) ([]byte, error) {
	var target bytes.Buffer
	writer := gzip.NewWriter(&target)
	if _, err := writer.Write([]byte(content)); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("compress runtime log: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("finish runtime log compression: %w", err)
	}
	return target.Bytes(), nil
}

func decodeRuntimeLog(content []byte, encoding string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "identity":
		return string(content), nil
	case runtimeLogArchiveEncoding:
		reader, err := gzip.NewReader(bytes.NewReader(content))
		if err != nil {
			return "", fmt.Errorf("open archived runtime log: %w", err)
		}
		decoded, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil {
			return "", fmt.Errorf("read archived runtime log: %w", readErr)
		}
		if closeErr != nil {
			return "", fmt.Errorf("close archived runtime log: %w", closeErr)
		}
		return string(decoded), nil
	default:
		return "", fmt.Errorf("unsupported runtime log encoding %q", encoding)
	}
}
