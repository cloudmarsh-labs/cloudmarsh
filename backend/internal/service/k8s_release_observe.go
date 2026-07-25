package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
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

type FlinkDeploymentObservation struct {
	Job                *FlinkObservedJob
	ReleaseID          string
	RestartNonce       int64
	Generation         int64
	ObservedGeneration int64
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

func (s *KubernetesReleaseService) ObserveFlinkDeploymentJob(
	ctx context.Context,
	namespace string,
	deploymentName string,
) (*FlinkObservedJob, error) {
	observed, err := s.ObserveFlinkDeployment(ctx, namespace, deploymentName)
	if err != nil || observed == nil {
		return nil, err
	}
	return observed.Job, nil
}

func (s *KubernetesReleaseService) ObserveFlinkDeployment(
	ctx context.Context,
	namespace string,
	deploymentName string,
) (*FlinkDeploymentObservation, error) {
	if s.initErr != nil {
		return nil, fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}
	deploymentName = strings.TrimSpace(deploymentName)
	if deploymentName == "" {
		return nil, nil
	}

	resource := schema.GroupVersionResource{
		Group:    "flink.apache.org",
		Version:  "v1beta1",
		Resource: "flinkdeployments",
	}
	deployment, err := s.client.Resource(resource).Namespace(namespace).Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		if k8serrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	observed := &FlinkDeploymentObservation{
		ReleaseID:  strings.TrimSpace(deployment.GetAnnotations()[managedRunReleaseIDAnnotation]),
		Generation: deployment.GetGeneration(),
	}
	if restartNonce, ok := nestedInt64Value(deployment.Object, "spec", "restartNonce"); ok {
		observed.RestartNonce = restartNonce
	}
	if generation, ok := nestedInt64Value(deployment.Object, "status", "observedGeneration"); ok {
		observed.ObservedGeneration = generation
	}

	jobManagerDeploymentStatus, _, _ := unstructured.NestedString(
		deployment.Object,
		"status",
		"jobManagerDeploymentStatus",
	)
	operatorError, _, _ := unstructured.NestedString(deployment.Object, "status", "error")
	operatorError = strings.TrimSpace(operatorError)
	jobManagerFailed := isTerminalJobManagerCrashLoop(jobManagerDeploymentStatus, operatorError)
	if !jobManagerFailed {
		operatorError = ""
	}

	state, _, _ := unstructured.NestedString(deployment.Object, "status", "jobStatus", "state")
	state = strings.ToUpper(strings.TrimSpace(state))
	if jobManagerFailed {
		state = "FAILED"
	}
	if state == "" {
		return observed, nil
	}
	jobID, _, _ := unstructured.NestedString(deployment.Object, "status", "jobStatus", "jobId")
	jobName, _, _ := unstructured.NestedString(deployment.Object, "status", "jobStatus", "jobName")
	job := &FlinkObservedJob{
		JobID:   strings.TrimSpace(jobID),
		JobName: strings.TrimSpace(jobName),
		State:   state,
	}
	if startedAt, ok := nestedFlinkStatusTime(deployment.Object, "startTime"); ok {
		job.StartedAt = &startedAt
	}
	if jobManagerFailed {
		finishedAt := time.Now()
		job.FinishedAt = &finishedAt
	} else if isTerminalFlinkState(state) {
		if finishedAt, ok := nestedFlinkStatusTime(deployment.Object, "updateTime"); ok {
			job.FinishedAt = &finishedAt
		}
	}
	if state == "FAILED" || state == "CANCELED" {
		job.ErrorSummary = firstNonEmptyString(
			operatorError,
			nestedFlinkStatusString(deployment.Object, "error"),
			nestedFlinkStatusString(deployment.Object, "message"),
		)
	}
	observed.Job = job
	return observed, nil
}

func isTerminalJobManagerCrashLoop(jobManagerDeploymentStatus string, operatorError string) bool {
	if !strings.EqualFold(strings.TrimSpace(jobManagerDeploymentStatus), "ERROR") {
		return false
	}

	var statusError struct {
		Message            string `json:"message"`
		AdditionalMetadata struct {
			Reason string `json:"reason"`
		} `json:"additionalMetadata"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(operatorError)), &statusError); err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(statusError.AdditionalMetadata.Reason), "CrashLoopBackOff") &&
		strings.Contains(strings.ToLower(statusError.Message), "back-off 5m0s")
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

	client := s.flinkHTTPClient
	if client == nil {
		client = newFlinkHTTPClient()
		defer client.CloseIdleConnections()
	}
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

func nestedFlinkStatusString(object map[string]any, field string) string {
	value, _, _ := unstructured.NestedString(object, "status", "jobStatus", field)
	return strings.TrimSpace(value)
}

func nestedFlinkStatusTime(object map[string]any, field string) (time.Time, bool) {
	value, exists, _ := unstructured.NestedFieldNoCopy(object, "status", "jobStatus", field)
	if !exists || value == nil {
		return time.Time{}, false
	}
	return parseFlinkStatusTime(value)
}

func nestedInt64Value(object map[string]any, fields ...string) (int64, bool) {
	value, exists, _ := unstructured.NestedFieldNoCopy(object, fields...)
	if !exists || value == nil {
		return 0, false
	}
	switch typed := value.(type) {
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	case float64:
		return int64(typed), true
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func parseFlinkStatusTime(value any) (time.Time, bool) {
	switch typed := value.(type) {
	case int64:
		if typed <= 0 {
			return time.Time{}, false
		}
		return time.UnixMilli(typed), true
	case int:
		if typed <= 0 {
			return time.Time{}, false
		}
		return time.UnixMilli(int64(typed)), true
	case float64:
		if typed <= 0 {
			return time.Time{}, false
		}
		return time.UnixMilli(int64(typed)), true
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return time.Time{}, false
		}
		if millis, err := strconv.ParseInt(trimmed, 10, 64); err == nil && millis > 0 {
			return time.UnixMilli(millis), true
		}
		if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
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
