package alert

import (
	"context"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"lakehouse-platform/backend/internal/config"
)

type Service struct {
	webhookURL string
	publicURL  string
	location   *time.Location
	sender     *weComSender
	inflight   sync.Map
}

func NewService(cfg config.Config) *Service {
	webhookURL := strings.TrimSpace(cfg.WeComAlertWebhookURL)
	location := time.Local
	if zone := strings.TrimSpace(cfg.AppTimeZone); zone != "" {
		if configured, err := time.LoadLocation(zone); err == nil {
			location = configured
		}
	}
	return &Service{
		webhookURL: webhookURL,
		publicURL:  strings.TrimRight(strings.TrimSpace(cfg.LakehousePublicURL), "/"),
		location:   location,
		sender:     newWeComSender(webhookURL),
	}
}

func (s *Service) Enabled() bool {
	return s != nil && strings.TrimSpace(s.webhookURL) != ""
}

func (s *Service) NotifySyncJobFailure(ctx context.Context, input SyncJobFailure) error {
	if !s.Enabled() {
		return nil
	}
	key := "sync-job:" + strings.TrimSpace(input.Job.ID) + ":" + strings.TrimSpace(input.Run.RunKey)
	if !s.begin(key) {
		return nil
	}
	sent := false
	defer s.finish(key, sent)

	reason := firstNonEmpty(input.RootCause, input.Run.ErrorSummary, input.RuntimeLogError, "同步任务失败，暂无明确错误摘要")
	message := buildSyncJobFailureMarkdown(alertDigest{
		Title:      "同步任务失败告警",
		Kind:       "同步任务",
		Name:       input.Job.Name,
		Status:     string(input.Run.Status),
		RunKey:     input.Run.RunKey,
		Reason:     reason,
		Link:       s.jobLink(input.Job.ID),
		OccurredAt: s.alertTime(failureTime(input.Run.FinishedAt, input.Run.UpdatedAt)),
	}, input)
	err := s.sender.SendMarkdown(ctx, message)
	sent = err == nil
	return err
}

func (s *Service) NotifyDAGFailure(ctx context.Context, input DAGFailure) error {
	if !s.Enabled() {
		return nil
	}
	key := "dag:" + strings.TrimSpace(input.Workflow.ID) + ":" + strings.TrimSpace(input.Run.RunKey)
	if !s.begin(key) {
		return nil
	}
	sent := false
	defer s.finish(key, sent)

	reason := firstNonEmpty(input.RootCause, input.Run.ErrorSummary, "DAG 任务失败，暂无明确错误摘要")
	message := buildDAGFailureMarkdown(alertDigest{
		Title:      "DAG任务失败告警",
		Kind:       "DAG任务",
		Name:       input.Workflow.Name,
		Status:     string(input.Run.Status),
		RunKey:     input.Run.RunKey,
		Reason:     reason,
		Link:       s.dagLink(input.Workflow.ID),
		OccurredAt: s.alertTime(failureTime(input.Run.FinishedAt, input.Run.UpdatedAt)),
	}, input)
	err := s.sender.SendMarkdown(ctx, message)
	sent = err == nil
	return err
}

func (s *Service) alertTime(value time.Time) time.Time {
	if s == nil || s.location == nil {
		return value
	}
	return value.In(s.location)
}

func (s *Service) begin(key string) bool {
	if strings.TrimSpace(key) == "" {
		return true
	}
	_, loaded := s.inflight.LoadOrStore(key, time.Now())
	return !loaded
}

func (s *Service) finish(key string, sent bool) {
	if strings.TrimSpace(key) == "" {
		return
	}
	if !sent {
		s.inflight.Delete(key)
		return
	}
	s.inflight.Store(key, time.Now())
}

func (s *Service) jobLink(jobID string) string {
	if s.publicURL == "" || strings.TrimSpace(jobID) == "" {
		return ""
	}
	return s.publicURL + "/jobs/" + strings.TrimSpace(jobID) + "/runs"
}

func (s *Service) dagLink(dagID string) string {
	if s.publicURL == "" || strings.TrimSpace(dagID) == "" {
		return ""
	}
	return s.publicURL + "/dags/" + strings.TrimSpace(dagID)
}

func failureTime(finishedAt *time.Time, fallback time.Time) time.Time {
	if finishedAt != nil {
		return *finishedAt
	}
	if !fallback.IsZero() {
		return fallback
	}
	return time.Now()
}
