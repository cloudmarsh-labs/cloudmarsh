package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	apimachineryyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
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

type KubernetesReleaseService struct {
	client    dynamic.Interface
	core      kubernetes.Interface
	namespace string
	initErr   error
}

func NewKubernetesReleaseService(cfg config.Config) *KubernetesReleaseService {
	clientConfig, err := loadKubernetesConfig(cfg)
	if err != nil {
		return &KubernetesReleaseService{
			namespace: cfg.KubernetesNamespace,
			initErr:   err,
		}
	}

	client, err := dynamic.NewForConfig(clientConfig)
	if err != nil {
		return &KubernetesReleaseService{
			namespace: cfg.KubernetesNamespace,
			initErr:   err,
		}
	}
	coreClient, err := kubernetes.NewForConfig(clientConfig)
	if err != nil {
		return &KubernetesReleaseService{
			namespace: cfg.KubernetesNamespace,
			initErr:   err,
		}
	}

	return &KubernetesReleaseService{
		client:    client,
		core:      coreClient,
		namespace: cfg.KubernetesNamespace,
	}
}

func (s *KubernetesReleaseService) Apply(ctx context.Context, configMapYAML string, preview domain.ArtifactPreview) error {
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	if err := s.applyManifest(ctx, configMapYAML); err != nil {
		return fmt.Errorf("apply configmap: %w", err)
	}
	if err := s.applyManifest(ctx, preview.FlinkDeploymentYAML); err != nil {
		return fmt.Errorf("apply flinkdeployment: %w", err)
	}

	if hasEnabledCronJob(preview.CronJobYAML) {
		if err := s.applyManifest(ctx, preview.CronJobYAML); err != nil {
			return fmt.Errorf("apply cronjob: %w", err)
		}
	} else if err := s.deleteIfExists(
		ctx,
		schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"},
		s.namespace,
		preview.Resources.CronJobName,
	); err != nil {
		return fmt.Errorf("delete disabled cronjob: %w", err)
	}

	return nil
}

func (s *KubernetesReleaseService) Replace(ctx context.Context, configMapYAML string, preview domain.ArtifactPreview) error {
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	if err := s.Delete(ctx, preview.Resources); err != nil {
		return err
	}
	if err := s.waitForReplaceableResources(ctx, preview.Resources, 2*time.Minute); err != nil {
		return err
	}
	return s.Apply(ctx, configMapYAML, preview)
}

func (s *KubernetesReleaseService) ApplySchedule(ctx context.Context, configMapYAML string, preview domain.ArtifactPreview) error {
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	namespace := preview.Resources.Namespace
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}

	if hasEnabledCronJob(preview.CronJobYAML) {
		if err := s.applyManifest(ctx, configMapYAML); err != nil {
			return fmt.Errorf("apply schedule configmap: %w", err)
		}
		if err := s.applyManifest(ctx, preview.CronJobYAML); err != nil {
			return fmt.Errorf("apply schedule cronjob: %w", err)
		}
		return nil
	}

	if err := s.deleteIfExists(
		ctx,
		schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"},
		namespace,
		preview.Resources.CronJobName,
	); err != nil {
		return fmt.Errorf("delete disabled cronjob: %w", err)
	}
	return nil
}

func (s *KubernetesReleaseService) ApplyDAGSchedule(ctx context.Context, namespace string, cronJobName string, cronJobYAML string) error {
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}
	if strings.TrimSpace(cronJobName) == "" {
		return errors.New("dag cronjob name is empty")
	}

	if hasEnabledCronJob(cronJobYAML) {
		if err := s.applyManifest(ctx, cronJobYAML); err != nil {
			return fmt.Errorf("apply dag cronjob: %w", err)
		}
		return nil
	}

	if err := s.deleteIfExists(
		ctx,
		schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"},
		namespace,
		cronJobName,
	); err != nil {
		return fmt.Errorf("delete disabled dag cronjob: %w", err)
	}
	return nil
}

func (s *KubernetesReleaseService) Delete(ctx context.Context, resources domain.ArtifactResources) error {
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	namespace := resources.Namespace
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}

	if err := s.deleteIfExists(
		ctx,
		schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"},
		namespace,
		resources.CronJobName,
	); err != nil {
		return fmt.Errorf("delete cronjob: %w", err)
	}
	if err := s.deleteLabeledResources(
		ctx,
		schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"},
		namespace,
		resources.LabelSelector,
	); err != nil {
		return fmt.Errorf("delete cron jobs: %w", err)
	}
	if err := s.deleteIfExists(
		ctx,
		schema.GroupVersionResource{Group: "flink.apache.org", Version: "v1beta1", Resource: "flinkdeployments"},
		namespace,
		resources.FlinkDeploymentName,
	); err != nil {
		return fmt.Errorf("delete flinkdeployment: %w", err)
	}
	if err := s.deleteIfExists(
		ctx,
		schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"},
		namespace,
		resources.ConfigMapName,
	); err != nil {
		return fmt.Errorf("delete configmap: %w", err)
	}

	return nil
}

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

func (s *KubernetesReleaseService) ServiceExists(ctx context.Context, namespace, serviceName string) (bool, error) {
	if s.initErr != nil {
		return false, fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}
	_, err := s.core.CoreV1().Services(namespace).Get(ctx, serviceName, metav1.GetOptions{})
	if err == nil {
		return true, nil
	}
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	return false, err
}

func (s *KubernetesReleaseService) ProxyServiceHTTP(
	ctx context.Context,
	namespace string,
	serviceName string,
	targetPath string,
	writer http.ResponseWriter,
	request *http.Request,
) error {
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}
	if strings.TrimSpace(targetPath) == "" {
		targetPath = "/"
	}
	if !strings.HasPrefix(targetPath, "/") {
		targetPath = "/" + targetPath
	}

	targetURL := &url.URL{
		Scheme: "http",
		Host:   fmt.Sprintf("%s.%s.svc.cluster.local:8081", serviceName, namespace),
	}

	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Path = targetPath
		req.URL.RawPath = targetPath
		req.Host = targetURL.Host
		req.Header.Del("Authorization")
	}
	proxy.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, err error) {
		http.Error(rw, fmt.Sprintf("proxy flink dashboard failed: %v", err), http.StatusBadGateway)
	}

	proxy.ServeHTTP(writer, request.WithContext(ctx))
	return nil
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

func loadKubernetesConfig(cfg config.Config) (*rest.Config, error) {
	if inCluster, err := rest.InClusterConfig(); err == nil {
		return inCluster, nil
	}
	if cfg.KubeConfigPath != "" {
		return clientcmd.BuildConfigFromFlags("", cfg.KubeConfigPath)
	}
	return nil, errors.New("neither in-cluster config nor KUBECONFIG is available")
}

func (s *KubernetesReleaseService) applyManifest(ctx context.Context, manifest string) error {
	decoder := apimachineryyaml.NewYAMLOrJSONDecoder(bytes.NewBufferString(manifest), 4096)
	for {
		var item map[string]any
		if err := decoder.Decode(&item); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if len(item) == 0 {
			continue
		}

		obj := &unstructured.Unstructured{Object: item}
		if obj.GetNamespace() == "" {
			obj.SetNamespace(s.namespace)
		}

		gvr, err := gvrFor(obj.GroupVersionKind())
		if err != nil {
			return err
		}

		resource := s.client.Resource(gvr).Namespace(obj.GetNamespace())
		existing, err := resource.Get(ctx, obj.GetName(), metav1.GetOptions{})
		if k8serrors.IsNotFound(err) {
			if _, err := resource.Create(ctx, obj, metav1.CreateOptions{}); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}

		obj.SetResourceVersion(existing.GetResourceVersion())
		if _, err := resource.Update(ctx, obj, metav1.UpdateOptions{}); err != nil {
			return err
		}
	}
}

func (s *KubernetesReleaseService) deleteIfExists(
	ctx context.Context,
	gvr schema.GroupVersionResource,
	namespace string,
	name string,
) error {
	if strings.TrimSpace(name) == "" {
		return nil
	}

	resource := s.client.Resource(gvr).Namespace(namespace)
	err := resource.Delete(ctx, name, metav1.DeleteOptions{})
	if err != nil && !k8serrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (s *KubernetesReleaseService) resourceExists(
	ctx context.Context,
	gvr schema.GroupVersionResource,
	namespace string,
	name string,
) (bool, error) {
	if strings.TrimSpace(name) == "" {
		return false, nil
	}

	_, err := s.client.Resource(gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		return true, nil
	}
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	return false, err
}

func (s *KubernetesReleaseService) waitForReplaceableResources(
	ctx context.Context,
	resources domain.ArtifactResources,
	timeout time.Duration,
) error {
	namespace := resources.Namespace
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}

	targets := []struct {
		label string
		gvr   schema.GroupVersionResource
		name  string
	}{
		{
			label: "flinkdeployment",
			gvr:   schema.GroupVersionResource{Group: "flink.apache.org", Version: "v1beta1", Resource: "flinkdeployments"},
			name:  resources.FlinkDeploymentName,
		},
		{
			label: "configmap",
			gvr:   schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"},
			name:  resources.ConfigMapName,
		},
		{
			label: "cronjob",
			gvr:   schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"},
			name:  resources.CronJobName,
		},
	}

	deadline := time.Now().Add(timeout)
	for {
		pending := make([]string, 0, len(targets))
		for _, target := range targets {
			exists, err := s.resourceExists(ctx, target.gvr, namespace, target.name)
			if err != nil {
				return fmt.Errorf("check deleting %s: %w", target.label, err)
			}
			if exists {
				pending = append(pending, target.label)
			}
		}
		if len(pending) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("旧 Kubernetes 资源仍在删除中，请稍后重试: %s", strings.Join(pending, ", "))
		}

		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *KubernetesReleaseService) deleteLabeledResources(
	ctx context.Context,
	gvr schema.GroupVersionResource,
	namespace string,
	labelSelector string,
) error {
	if strings.TrimSpace(labelSelector) == "" {
		return nil
	}

	resource := s.client.Resource(gvr).Namespace(namespace)
	list, err := resource.List(ctx, metav1.ListOptions{LabelSelector: labelSelector})
	if err != nil {
		return err
	}
	for _, item := range list.Items {
		if err := resource.Delete(ctx, item.GetName(), metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func hasEnabledCronJob(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed != "" && !strings.HasPrefix(trimmed, "#")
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

func gvrFor(gvk schema.GroupVersionKind) (schema.GroupVersionResource, error) {
	switch {
	case gvk.Group == "" && gvk.Version == "v1" && gvk.Kind == "ConfigMap":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, nil
	case gvk.Group == "batch" && gvk.Version == "v1" && gvk.Kind == "CronJob":
		return schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"}, nil
	case gvk.Group == "flink.apache.org" && gvk.Version == "v1beta1" && gvk.Kind == "FlinkDeployment":
		return schema.GroupVersionResource{Group: "flink.apache.org", Version: "v1beta1", Resource: "flinkdeployments"}, nil
	default:
		return schema.GroupVersionResource{}, fmt.Errorf("unsupported resource kind: %s", gvk.String())
	}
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
