package service

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type FlinkCheckpointSummary struct {
	Completed       int        `json:"completed"`
	Failed          int        `json:"failed"`
	InProgress      int        `json:"inProgress"`
	LastDurationMs  *int64     `json:"lastDurationMs,omitempty"`
	LastCompletedAt *time.Time `json:"lastCompletedAt,omitempty"`
}

type FlinkJobSummary struct {
	FlinkJobID    string                 `json:"flinkJobId"`
	JobName       string                 `json:"jobName,omitempty"`
	State         string                 `json:"state,omitempty"`
	StartedAt     *time.Time             `json:"startedAt,omitempty"`
	UptimeSeconds int64                  `json:"uptimeSeconds"`
	Checkpoint    FlinkCheckpointSummary `json:"checkpoint"`
}

// FlinkSummary reads the real runtime facts from the Flink REST service.
// It intentionally does not use Kubernetes list/watch.
func (s *JobService) FlinkSummary(auth AuthContext, id string) (*FlinkJobSummary, error) {
	job, err := s.Get(auth, id)
	if err != nil {
		return nil, err
	}
	if job.LastRun == nil || strings.TrimSpace(job.LastRun.FlinkJobID) == "" {
		return nil, nil
	}

	resources := s.templates.ResourceRefs(job)
	serviceName := k8sJoinedName(resources.FlinkDeploymentName, "rest", 63)
	return s.releaser.FlinkJobSummary(
		context.Background(),
		resources.Namespace,
		serviceName,
		strings.TrimSpace(job.LastRun.FlinkJobID),
	)
}

func (s *KubernetesReleaseService) FlinkJobSummary(
	ctx context.Context,
	namespace string,
	serviceName string,
	flinkJobID string,
) (*FlinkJobSummary, error) {
	if strings.TrimSpace(serviceName) == "" || strings.TrimSpace(flinkJobID) == "" {
		return nil, nil
	}

	var details struct {
		Jid       string `json:"jid"`
		Name      string `json:"name"`
		State     string `json:"state"`
		StartTime int64  `json:"start-time"`
		EndTime   int64  `json:"end-time"`
	}
	jobPath := "/jobs/" + url.PathEscape(flinkJobID)
	if err := s.getFlinkJSON(ctx, namespace, serviceName, jobPath, &details); err != nil {
		return nil, fmt.Errorf("read flink job summary: %w", err)
	}

	summary := &FlinkJobSummary{
		FlinkJobID: details.Jid,
		JobName:    details.Name,
		State:      strings.ToUpper(strings.TrimSpace(details.State)),
	}
	if summary.FlinkJobID == "" {
		summary.FlinkJobID = flinkJobID
	}
	if details.StartTime > 0 {
		startedAt := time.UnixMilli(details.StartTime)
		summary.StartedAt = &startedAt
		end := time.Now()
		if details.EndTime > 0 {
			end = time.UnixMilli(details.EndTime)
		}
		if uptime := int64(end.Sub(startedAt).Seconds()); uptime > 0 {
			summary.UptimeSeconds = uptime
		}
	}

	var checkpoints struct {
		Counts struct {
			Completed  int `json:"completed"`
			Failed     int `json:"failed"`
			InProgress int `json:"in_progress"`
		} `json:"counts"`
		Latest struct {
			Completed *struct {
				EndToEndDuration   int64 `json:"end_to_end_duration"`
				TriggerTimestamp   int64 `json:"trigger_timestamp"`
				LatestAckTimestamp int64 `json:"latest_ack_timestamp"`
			} `json:"completed"`
		} `json:"latest"`
	}
	if err := s.getFlinkJSON(ctx, namespace, serviceName, jobPath+"/checkpoints", &checkpoints); err == nil {
		summary.Checkpoint.Completed = checkpoints.Counts.Completed
		summary.Checkpoint.Failed = checkpoints.Counts.Failed
		summary.Checkpoint.InProgress = checkpoints.Counts.InProgress
		if latest := checkpoints.Latest.Completed; latest != nil {
			duration := latest.EndToEndDuration
			summary.Checkpoint.LastDurationMs = &duration
			timestamp := latest.LatestAckTimestamp
			if timestamp <= 0 {
				timestamp = latest.TriggerTimestamp
			}
			if timestamp > 0 {
				completedAt := time.UnixMilli(timestamp)
				summary.Checkpoint.LastCompletedAt = &completedAt
			}
		}
	}

	return summary, nil
}
