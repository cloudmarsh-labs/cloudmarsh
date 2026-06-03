package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"lakehouse-platform/backend/internal/domain"
)

func (s *KubernetesReleaseService) RuntimeLogs(ctx context.Context, resources domain.ArtifactResources) (domain.RuntimeLogSnapshot, error) {
	if s.initErr != nil {
		return domain.RuntimeLogSnapshot{}, fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	namespace := resources.Namespace
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}

	pods, err := s.selectFlinkLogPods(ctx, namespace, resources)
	if err != nil {
		return domain.RuntimeLogSnapshot{}, err
	}

	tailLines := int64(2000)
	var lastErr error
	for _, pod := range pods {
		req := s.core.CoreV1().Pods(namespace).GetLogs(pod.Name, &corev1.PodLogOptions{
			Container: "flink-main-container",
			TailLines: &tailLines,
		})
		stream, err := req.Stream(ctx)
		if err != nil {
			lastErr = err
			if k8serrors.IsNotFound(err) || strings.Contains(strings.ToLower(err.Error()), "not found") {
				continue
			}
			if errors.Is(err, context.DeadlineExceeded) || strings.Contains(strings.ToLower(err.Error()), "deadline exceeded") {
				return domain.RuntimeLogSnapshot{}, errors.New("日志读取超时，请稍后重试")
			}
			continue
		}
		body, err := io.ReadAll(stream)
		closeErr := stream.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if closeErr != nil {
			lastErr = closeErr
			continue
		}

		return domain.RuntimeLogSnapshot{
			PodName:     pod.Name,
			Container:   "flink-main-container",
			Content:     string(body),
			CollectedAt: metav1.Now().Time,
		}, nil
	}

	if lastErr != nil {
		return domain.RuntimeLogSnapshot{}, fmt.Errorf("没有可读取日志的当前 Pod: %w", lastErr)
	}
	return domain.RuntimeLogSnapshot{}, errors.New("当前 Deployment 暂无可读取日志的 Pod")
}

func (s *KubernetesReleaseService) RuntimePodEvents(ctx context.Context, resources domain.ArtifactResources) (string, error) {
	if s.initErr != nil {
		return "", fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	namespace := resources.Namespace
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}

	pods, err := s.selectFlinkLogPods(ctx, namespace, resources)
	if err != nil {
		return "", err
	}
	if len(pods) == 0 {
		return "未找到当前 FlinkDeployment 对应的 Pod 事件。", nil
	}

	return s.formatRuntimePodEvents(ctx, namespace, pods)
}

func (s *KubernetesReleaseService) selectFlinkLogPods(
	ctx context.Context,
	namespace string,
	resources domain.ArtifactResources,
) ([]corev1.Pod, error) {
	pods, err := s.currentDeploymentPods(ctx, namespace, resources)
	if err != nil {
		return nil, err
	}
	if len(pods) == 0 {
		pods, err = s.labeledFlinkPods(ctx, namespace, resources)
		if err != nil {
			return nil, err
		}
	}
	if len(pods) == 0 {
		return nil, errors.New("未找到当前 FlinkDeployment 对应的 Pod")
	}

	candidates := make([]corev1.Pod, 0, len(pods))
	for index := range pods {
		pod := &pods[index]
		if pod.DeletionTimestamp != nil {
			continue
		}
		candidates = append(candidates, *pod)
	}
	if len(candidates) == 0 {
		return nil, errors.New("当前 FlinkDeployment 的 Pod 正在删除或重建，暂时没有可读取日志的 Pod")
	}

	sortFlinkLogPods(candidates, resources)
	return candidates, nil
}

func (s *KubernetesReleaseService) currentDeploymentPods(
	ctx context.Context,
	namespace string,
	resources domain.ArtifactResources,
) ([]corev1.Pod, error) {
	deployment, err := s.core.AppsV1().Deployments(namespace).Get(ctx, resources.FlinkDeploymentName, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	selector := labelsFromMap(deployment.Spec.Selector.MatchLabels)
	if selector == "" {
		return nil, nil
	}

	pods, matched, err := s.currentReplicaSetPods(ctx, namespace, *deployment, selector)
	if err != nil {
		return nil, err
	}
	if matched {
		return pods, nil
	}

	podList, err := s.core.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}
	return podList.Items, nil
}

func (s *KubernetesReleaseService) currentReplicaSetPods(
	ctx context.Context,
	namespace string,
	deployment appsv1.Deployment,
	deploymentSelector string,
) ([]corev1.Pod, bool, error) {
	replicaSets, err := s.core.AppsV1().ReplicaSets(namespace).List(ctx, metav1.ListOptions{LabelSelector: deploymentSelector})
	if err != nil {
		return nil, false, err
	}

	ownedReplicaSets := make([]appsv1.ReplicaSet, 0, len(replicaSets.Items))
	for _, replicaSet := range replicaSets.Items {
		if replicaSet.DeletionTimestamp != nil {
			continue
		}
		if !isOwnedBy(replicaSet.OwnerReferences, "Deployment", deployment.Name, string(deployment.UID)) {
			continue
		}
		ownedReplicaSets = append(ownedReplicaSets, replicaSet)
	}
	if len(ownedReplicaSets) == 0 {
		return nil, false, nil
	}

	sortReplicaSetsByFreshness(ownedReplicaSets)
	for _, replicaSet := range ownedReplicaSets {
		selector := labelsFromMap(replicaSet.Spec.Selector.MatchLabels)
		if selector == "" {
			continue
		}
		pods, err := s.core.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
		if err != nil {
			return nil, false, err
		}

		matchedPods := make([]corev1.Pod, 0, len(pods.Items))
		for _, pod := range pods.Items {
			if !isOwnedBy(pod.OwnerReferences, "ReplicaSet", replicaSet.Name, string(replicaSet.UID)) {
				continue
			}
			matchedPods = append(matchedPods, pod)
		}
		if len(matchedPods) > 0 {
			return matchedPods, true, nil
		}
	}
	return nil, false, nil
}

func (s *KubernetesReleaseService) labeledFlinkPods(
	ctx context.Context,
	namespace string,
	resources domain.ArtifactResources,
) ([]corev1.Pod, error) {
	pods, err := s.core.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: resources.LabelSelector,
	})
	if err != nil {
		return nil, err
	}
	return pods.Items, nil
}

func (s *KubernetesReleaseService) formatRuntimePodEvents(
	ctx context.Context,
	namespace string,
	pods []corev1.Pod,
) (string, error) {
	const maxPods = 5
	const maxEventsPerPod = 20

	var sections []string
	for index, pod := range pods {
		if index >= maxPods {
			break
		}

		events, err := s.podEvents(ctx, namespace, pod.Name)
		if err != nil {
			return "", err
		}

		var builder strings.Builder
		builder.WriteString(fmt.Sprintf("Pod: %s\n", pod.Name))
		builder.WriteString(fmt.Sprintf("Phase: %s\n", pod.Status.Phase))
		if len(events) == 0 {
			builder.WriteString("Events: 未查询到相关事件\n")
			sections = append(sections, builder.String())
			continue
		}

		builder.WriteString("Events:\n")
		for eventIndex, event := range events {
			if eventIndex >= maxEventsPerPod {
				break
			}
			builder.WriteString(formatPodEvent(event))
			builder.WriteByte('\n')
		}
		sections = append(sections, strings.TrimRight(builder.String(), "\n"))
	}

	if len(sections) == 0 {
		return "未查询到当前 Pod 相关事件。", nil
	}
	return strings.Join(sections, "\n\n"), nil
}

func (s *KubernetesReleaseService) podEvents(ctx context.Context, namespace string, podName string) ([]corev1.Event, error) {
	eventList, err := s.core.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fmt.Sprintf("involvedObject.kind=Pod,involvedObject.name=%s", podName),
	})
	if err != nil {
		return nil, err
	}

	events := eventList.Items
	sort.SliceStable(events, func(i, j int) bool {
		return eventTimestamp(events[i]).After(eventTimestamp(events[j]))
	})
	return events, nil
}

func formatPodEvent(event corev1.Event) string {
	eventType := strings.TrimSpace(event.Type)
	if eventType == "" {
		eventType = "-"
	}
	reason := strings.TrimSpace(event.Reason)
	if reason == "" {
		reason = "-"
	}
	message := strings.TrimSpace(strings.ReplaceAll(event.Message, "\n", " "))
	if message == "" {
		message = "-"
	}

	return fmt.Sprintf(
		"- time=%s type=%s reason=%s count=%d message=%s",
		eventTimestamp(event).Format(time.RFC3339),
		eventType,
		reason,
		event.Count,
		message,
	)
}

func eventTimestamp(event corev1.Event) time.Time {
	if !event.EventTime.IsZero() {
		return event.EventTime.Time
	}
	if !event.LastTimestamp.IsZero() {
		return event.LastTimestamp.Time
	}
	if !event.FirstTimestamp.IsZero() {
		return event.FirstTimestamp.Time
	}
	return event.CreationTimestamp.Time
}

func sortFlinkLogPods(pods []corev1.Pod, resources domain.ArtifactResources) {
	sort.SliceStable(pods, func(i, j int) bool {
		left := flinkLogPodRank(pods[i], resources)
		right := flinkLogPodRank(pods[j], resources)
		if left != right {
			return left < right
		}
		return pods[i].CreationTimestamp.Time.After(pods[j].CreationTimestamp.Time)
	})
}

func flinkLogPodRank(pod corev1.Pod, resources domain.ArtifactResources) int {
	if pod.Status.Phase == corev1.PodRunning && isJobManagerPod(pod, resources) {
		return 0
	}
	if pod.Status.Phase == corev1.PodRunning {
		return 1
	}
	if isJobManagerPod(pod, resources) {
		return 2
	}
	return 3
}

func labelsFromMap(values map[string]string) string {
	if len(values) == 0 {
		return ""
	}
	return labels.SelectorFromSet(labels.Set(values)).String()
}

func sortReplicaSetsByFreshness(replicaSets []appsv1.ReplicaSet) {
	sort.SliceStable(replicaSets, func(i, j int) bool {
		leftRevision := replicaSetRevision(replicaSets[i])
		rightRevision := replicaSetRevision(replicaSets[j])
		if leftRevision != rightRevision {
			return leftRevision > rightRevision
		}
		return replicaSets[i].CreationTimestamp.Time.After(replicaSets[j].CreationTimestamp.Time)
	})
}

func replicaSetRevision(replicaSet appsv1.ReplicaSet) int64 {
	value := strings.TrimSpace(replicaSet.Annotations["deployment.kubernetes.io/revision"])
	if value == "" {
		return 0
	}
	revision, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0
	}
	return revision
}

func isOwnedBy(references []metav1.OwnerReference, kind string, name string, uid string) bool {
	for _, reference := range references {
		if reference.Kind != kind || reference.Name != name {
			continue
		}
		if uid != "" && string(reference.UID) != uid {
			continue
		}
		return true
	}
	return false
}

func isJobManagerPod(pod corev1.Pod, resources domain.ArtifactResources) bool {
	return strings.Contains(pod.Name, "-jm-") || strings.HasPrefix(pod.Name, resources.JobManagerPodPrefix)
}
