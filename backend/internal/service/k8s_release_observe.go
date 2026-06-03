package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type CronTriggeredJob struct {
	Name              string
	KubernetesJobName string
	TriggeredAt       time.Time
	StartedAt         *time.Time
	FinishedAt        *time.Time
	Failed            bool
	FailureReason     string
}

type FlinkObservedJob struct {
	JobID        string
	JobName      string
	State        string
	StartedAt    *time.Time
	FinishedAt   *time.Time
	ErrorSummary string
}

func (s *KubernetesReleaseService) ListCronTriggeredJobs(
	ctx context.Context,
	namespace string,
	cronJobName string,
	labelSelector string,
) ([]CronTriggeredJob, error) {
	if s.initErr != nil {
		return nil, fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}
	if strings.TrimSpace(cronJobName) == "" {
		return []CronTriggeredJob{}, nil
	}

	jobs, err := s.listCronJobChildren(ctx, namespace, cronJobName, labelSelector)
	if err != nil {
		return nil, err
	}

	runs := make([]CronTriggeredJob, 0, len(jobs.Items))
	for _, item := range jobs.Items {
		if !ownedByCronJob(item.OwnerReferences, cronJobName) {
			continue
		}
		triggeredAt := scheduledTimestampOf(item)
		run := CronTriggeredJob{
			Name:              scheduledRunKey(cronJobName, triggeredAt),
			KubernetesJobName: item.Name,
			TriggeredAt:       triggeredAt,
		}
		if item.Status.StartTime != nil {
			startedAt := item.Status.StartTime.Time
			run.StartedAt = &startedAt
		}
		if item.Status.CompletionTime != nil {
			finishedAt := item.Status.CompletionTime.Time
			run.FinishedAt = &finishedAt
		}
		for _, condition := range item.Status.Conditions {
			if condition.Type != batchv1.JobFailed || condition.Status != corev1.ConditionTrue {
				continue
			}
			run.Failed = true
			run.FailureReason = strings.TrimSpace(strings.Join([]string{condition.Reason, condition.Message}, ": "))
			break
		}
		runs = append(runs, run)
	}

	lastSchedule, err := s.lastCronScheduleTime(ctx, namespace, cronJobName)
	if err != nil {
		return nil, err
	}
	if lastSchedule != nil && !hasCronRunNear(runs, *lastSchedule) {
		runs = append(runs, CronTriggeredJob{
			Name:        scheduledRunKey(cronJobName, *lastSchedule),
			TriggeredAt: *lastSchedule,
		})
	}

	sort.Slice(runs, func(i, j int) bool {
		return runs[i].TriggeredAt.After(runs[j].TriggeredAt)
	})
	return runs, nil
}

func (s *KubernetesReleaseService) listCronJobChildren(
	ctx context.Context,
	namespace string,
	cronJobName string,
	labelSelector string,
) (*batchv1.JobList, error) {
	listOptions := metav1.ListOptions{}
	if strings.TrimSpace(labelSelector) != "" {
		listOptions.LabelSelector = labelSelector
	}

	jobs, err := s.core.BatchV1().Jobs(namespace).List(ctx, listOptions)
	if err != nil {
		return nil, err
	}
	if len(jobs.Items) > 0 || strings.TrimSpace(labelSelector) == "" {
		return jobs, nil
	}

	return s.core.BatchV1().Jobs(namespace).List(ctx, metav1.ListOptions{})
}

func (s *KubernetesReleaseService) lastCronScheduleTime(ctx context.Context, namespace string, cronJobName string) (*time.Time, error) {
	cronJob, err := s.core.BatchV1().CronJobs(namespace).Get(ctx, cronJobName, metav1.GetOptions{})
	if err != nil {
		if k8serrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if cronJob.Status.LastScheduleTime == nil {
		return nil, nil
	}
	lastSchedule := cronJob.Status.LastScheduleTime.Time
	return &lastSchedule, nil
}

func (s *KubernetesReleaseService) ObserveLatestFlinkJob(
	ctx context.Context,
	namespace string,
	serviceName string,
) (*FlinkObservedJob, error) {
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}
	if strings.TrimSpace(serviceName) == "" {
		return nil, nil
	}

	available, err := s.ServiceExists(ctx, namespace, serviceName)
	if err != nil || !available {
		return nil, err
	}

	var overview struct {
		Jobs []struct {
			JobID            string `json:"jid"`
			Name             string `json:"name"`
			State            string `json:"state"`
			StartTime        int64  `json:"start-time"`
			EndTime          int64  `json:"end-time"`
			LastModification int64  `json:"last-modification"`
		} `json:"jobs"`
	}
	if err := s.getFlinkJSON(ctx, namespace, serviceName, "/jobs/overview", &overview); err != nil {
		return nil, err
	}
	if len(overview.Jobs) == 0 {
		return nil, nil
	}

	sort.Slice(overview.Jobs, func(i, j int) bool {
		left := maxInt64(overview.Jobs[i].LastModification, overview.Jobs[i].StartTime)
		right := maxInt64(overview.Jobs[j].LastModification, overview.Jobs[j].StartTime)
		return left > right
	})

	selected := overview.Jobs[0]
	observed := &FlinkObservedJob{
		JobID:   selected.JobID,
		JobName: selected.Name,
		State:   strings.ToUpper(strings.TrimSpace(selected.State)),
	}
	if selected.StartTime > 0 {
		startedAt := time.UnixMilli(selected.StartTime)
		observed.StartedAt = &startedAt
	}
	if selected.EndTime > 0 {
		finishedAt := time.UnixMilli(selected.EndTime)
		observed.FinishedAt = &finishedAt
	}

	if observed.State == "FAILED" || observed.State == "CANCELED" {
		observed.ErrorSummary = s.flinkJobErrorSummary(ctx, namespace, serviceName, observed.JobID)
	}

	return observed, nil
}

func ownedByCronJob(references []metav1.OwnerReference, cronJobName string) bool {
	for _, reference := range references {
		if reference.Kind == "CronJob" && reference.Name == cronJobName {
			return true
		}
	}
	return false
}

func hasCronRunNear(runs []CronTriggeredJob, scheduleTime time.Time) bool {
	for _, run := range runs {
		if run.TriggeredAt.Sub(scheduleTime).Abs() <= time.Minute {
			return true
		}
	}
	return false
}

func scheduledTimestampOf(job batchv1.Job) time.Time {
	if value := strings.TrimSpace(job.Annotations["batch.kubernetes.io/cronjob-scheduled-timestamp"]); value != "" {
		if parsed, err := time.Parse(time.RFC3339, value); err == nil {
			return parsed
		}
	}
	return job.CreationTimestamp.Time
}

func (s *KubernetesReleaseService) getFlinkJSON(
	ctx context.Context,
	namespace string,
	serviceName string,
	path string,
	target any,
) error {
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		fmt.Sprintf("http://%s.%s.svc.cluster.local:8081%s", serviceName, namespace, path),
		nil,
	)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("flink rest request failed: %s", strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(response.Body).Decode(target)
}

func (s *KubernetesReleaseService) flinkJobErrorSummary(
	ctx context.Context,
	namespace string,
	serviceName string,
	jobID string,
) string {
	if strings.TrimSpace(jobID) == "" {
		return ""
	}

	var payload struct {
		RootException string `json:"root-exception"`
		AllExceptions []struct {
			Exception string `json:"exception"`
		} `json:"all-exceptions"`
	}
	if err := s.getFlinkJSON(ctx, namespace, serviceName, fmt.Sprintf("/jobs/%s/exceptions", jobID), &payload); err != nil {
		return ""
	}
	if text := strings.TrimSpace(payload.RootException); text != "" {
		return text
	}
	if len(payload.AllExceptions) > 0 {
		return strings.TrimSpace(payload.AllExceptions[0].Exception)
	}
	return ""
}

func maxInt64(left int64, right int64) int64 {
	if left > right {
		return left
	}
	return right
}
