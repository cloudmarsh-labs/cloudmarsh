package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const backfillSensorDisabledCronJobYAML = "# scheduling disabled\n"

func (s *BackfillSensorService) syncBackfillSensorSchedule(rule domain.BackfillSensorRule) error {
	if s == nil || s.jobs == nil || s.jobs.releaser == nil {
		return nil
	}
	return s.jobs.releaser.ApplyDAGSchedule(
		context.Background(),
		s.cfg.KubernetesNamespace,
		backfillSensorCronJobName(rule),
		s.buildBackfillSensorCronJobYAML(rule),
	)
}

func (s *BackfillSensorService) buildBackfillSensorCronJobYAML(rule domain.BackfillSensorRule) string {
	if !shouldHaveBackfillSensorCronJob(rule) {
		return backfillSensorDisabledCronJobYAML
	}
	image := strings.TrimSpace(s.cfg.KubernetesDAGRunnerImage)
	if image == "" {
		return backfillSensorDisabledCronJobYAML
	}
	cronJobName := backfillSensorCronJobName(rule)
	return fmt.Sprintf(`apiVersion: batch/v1
kind: CronJob
metadata:
  name: %s
  namespace: %s
  labels:
%s
spec:
  schedule: "%s"
  timeZone: "Asia/Shanghai"
  startingDeadlineSeconds: 300
  concurrencyPolicy: Forbid
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 3
  jobTemplate:
    metadata:
      labels:
%s
    spec:
      activeDeadlineSeconds: 21600
      backoffLimit: 0
      template:
        metadata:
          labels:
%s
        spec:
          serviceAccountName: %s
          restartPolicy: Never
          containers:
            - name: backfill-sensor-runner
              image: %s
              imagePullPolicy: Always
              envFrom:
                - configMapRef:
                    name: lakehouse-platform-config
              env:
                - name: TZ
                  value: "Asia/Shanghai"
              command:
                - /app/lakehouse-platform
              args:
                - backfill-sensor-run
                - --sensor-id
                - %s
                - --tenant-id
                - %s
`, cronJobName, s.cfg.KubernetesNamespace, backfillSensorResourceLabelsYAML(rule, 4), backfillSensorCronSchedule(rule), backfillSensorResourceLabelsYAML(rule, 8), backfillSensorResourceLabelsYAML(rule, 12), s.cfg.KubernetesCronJobSA, image, rule.ID, rule.TenantID)
}

func shouldHaveBackfillSensorCronJob(rule domain.BackfillSensorRule) bool {
	return rule.Status == domain.BackfillSensorStatusActive || rule.Status == domain.BackfillSensorStatusError
}

func backfillSensorCronJobName(rule domain.BackfillSensorRule) string {
	return k8sJoinedName("backfill-sensor", shortK8sSuffix(rule.ID), 52)
}

func backfillSensorResourceLabelsYAML(rule domain.BackfillSensorRule, spaces int) string {
	padding := strings.Repeat(" ", spaces)
	safeName := k8sName(rule.Name)
	return strings.Join([]string{
		fmt.Sprintf("%sapp.kubernetes.io/name: lakehouse-platform", padding),
		fmt.Sprintf("%sapp.kubernetes.io/part-of: lakehouse-platform", padding),
		fmt.Sprintf("%sapp.kubernetes.io/managed-by: lakehouse-platform-api", padding),
		fmt.Sprintf("%slakehouse-platform/backfill-sensor-id: %q", padding, rule.ID),
		fmt.Sprintf("%slakehouse-platform/backfill-sensor-name: %q", padding, safeName),
	}, "\n")
}

func backfillSensorCronSchedule(rule domain.BackfillSensorRule) string {
	value := backfillSensorIntervalValue(rule)
	unit := backfillSensorIntervalUnit(rule)
	switch unit {
	case domain.BackfillSensorIntervalMonth:
		if value > 1 && value <= 12 && 12%value == 0 {
			return fmt.Sprintf("0 0 1 */%d *", value)
		}
		return "0 0 1 * *"
	case domain.BackfillSensorIntervalDay:
		if value > 1 && value <= 28 && 28%value == 0 {
			return fmt.Sprintf("0 0 */%d * *", value)
		}
		return "0 0 * * *"
	default:
		if value > 1 && value <= 23 && 24%value == 0 {
			return fmt.Sprintf("0 */%d * * *", value)
		}
		return "0 * * * *"
	}
}

func backfillSensorDue(rule domain.BackfillSensorRule, now time.Time) bool {
	if rule.LastScanAt == nil || rule.LastScanAt.IsZero() {
		return true
	}
	location := currentBackfillTimeLocation()
	lastScannedAt := rule.LastScanAt.In(location)
	current := now.In(location)
	value := backfillSensorIntervalValue(rule)
	if value <= 0 {
		value = 1
	}

	switch backfillSensorIntervalUnit(rule) {
	case domain.BackfillSensorIntervalMonth:
		lastSlot := time.Date(lastScannedAt.Year(), lastScannedAt.Month(), 1, 0, 0, 0, 0, location)
		currentSlot := time.Date(current.Year(), current.Month(), 1, 0, 0, 0, 0, location)
		return !lastSlot.AddDate(0, value, 0).After(currentSlot)
	case domain.BackfillSensorIntervalDay:
		lastSlot := time.Date(lastScannedAt.Year(), lastScannedAt.Month(), lastScannedAt.Day(), 0, 0, 0, 0, location)
		currentSlot := time.Date(current.Year(), current.Month(), current.Day(), 0, 0, 0, 0, location)
		return !lastSlot.AddDate(0, 0, value).After(currentSlot)
	default:
		lastSlot := time.Date(lastScannedAt.Year(), lastScannedAt.Month(), lastScannedAt.Day(), lastScannedAt.Hour(), 0, 0, 0, location)
		currentSlot := time.Date(current.Year(), current.Month(), current.Day(), current.Hour(), 0, 0, 0, location)
		return !lastSlot.Add(time.Duration(value) * time.Hour).After(currentSlot)
	}
}

func (s *BackfillSensorService) ReconcileSchedules(ctx context.Context) error {
	if s == nil || s.store == nil {
		return nil
	}
	rules, err := s.store.ListBackfillSensorsForScheduleSync()
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.syncBackfillSensorSchedule(rule); err != nil {
			return err
		}
	}
	return nil
}

func (s *BackfillSensorService) RunScheduledWithContext(ctx context.Context, tenantID, sensorID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	rule, err := s.store.GetBackfillSensor(strings.TrimSpace(tenantID), strings.TrimSpace(sensorID))
	if err != nil {
		return err
	}
	rule.Version = normalizeBackfillSensorRuleVersion(rule.Version)
	if !shouldHaveBackfillSensorCronJob(rule) {
		return nil
	}
	if !backfillSensorDue(rule, time.Now()) {
		return nil
	}
	if _, err := s.scanRule(ctx, rule, false); err != nil {
		message := strings.TrimSpace(err.Error())
		if strings.Contains(message, "正在扫描中") || strings.Contains(message, "claim 已失效") {
			return nil
		}
		return err
	}
	return nil
}
