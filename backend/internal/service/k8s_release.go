package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

type KubernetesReleaseService struct {
	client          dynamic.Interface
	core            kubernetes.Interface
	kubeHTTPClient  *http.Client
	flinkHTTPClient *http.Client
	namespace       string
	initErr         error
}

func NewKubernetesReleaseService(cfg config.Config) *KubernetesReleaseService {
	clientConfig, err := loadKubernetesConfig(cfg)
	if err != nil {
		return &KubernetesReleaseService{
			namespace: cfg.KubernetesNamespace,
			initErr:   err,
		}
	}

	kubeHTTPClient, err := rest.HTTPClientFor(clientConfig)
	if err != nil {
		return &KubernetesReleaseService{
			namespace: cfg.KubernetesNamespace,
			initErr:   err,
		}
	}
	client, err := dynamic.NewForConfigAndClient(clientConfig, kubeHTTPClient)
	if err != nil {
		return &KubernetesReleaseService{
			namespace: cfg.KubernetesNamespace,
			initErr:   err,
		}
	}
	coreClient, err := kubernetes.NewForConfigAndClient(clientConfig, kubeHTTPClient)
	if err != nil {
		return &KubernetesReleaseService{
			namespace: cfg.KubernetesNamespace,
			initErr:   err,
		}
	}

	return &KubernetesReleaseService{
		client:          client,
		core:            coreClient,
		kubeHTTPClient:  kubeHTTPClient,
		flinkHTTPClient: newFlinkHTTPClient(),
		namespace:       cfg.KubernetesNamespace,
	}
}

func (s *KubernetesReleaseService) CloseIdleConnections() {
	if s == nil {
		return
	}
	if s.kubeHTTPClient != nil {
		s.kubeHTTPClient.CloseIdleConnections()
	}
	if s.flinkHTTPClient != nil {
		s.flinkHTTPClient.CloseIdleConnections()
	}
}

// ReadConfigMapData reads one key from a ConfigMap in any namespace allowed by
// the backend ServiceAccount. This lets the platform consume a Helm-managed
// Trino access-control ConfigMap directly instead of maintaining a duplicate.
func (s *KubernetesReleaseService) ReadConfigMapData(ctx context.Context, namespace, name, key string) ([]byte, error) {
	if s == nil || s.core == nil {
		if s != nil && s.initErr != nil {
			return nil, fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
		}
		return nil, errors.New("kubernetes client unavailable")
	}
	namespace = strings.TrimSpace(namespace)
	if namespace == "" {
		namespace = s.namespace
	}
	name = strings.TrimSpace(name)
	key = strings.TrimSpace(key)
	if name == "" || key == "" {
		return nil, errors.New("ConfigMap name and key are required")
	}
	configMap, err := s.core.CoreV1().ConfigMaps(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("read ConfigMap %s/%s: %w", namespace, name, err)
	}
	value, ok := configMap.Data[key]
	if !ok {
		return nil, fmt.Errorf("ConfigMap %s/%s does not contain key %q", namespace, name, key)
	}
	return []byte(value), nil
}

func newFlinkHTTPClient() *http.Client {
	transport, _ := http.DefaultTransport.(*http.Transport)
	if transport == nil {
		return &http.Client{Timeout: 5 * time.Second}
	}
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: transport.Clone(),
	}
}

func (s *KubernetesReleaseService) Apply(ctx context.Context, configMapYAML string, preview domain.ArtifactPreview) error {
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	if err := s.applyManifest(ctx, configMapYAML); err != nil {
		return fmt.Errorf("apply configmap: %w", err)
	}
	// Create or rotate the connection Secret before the FlinkDeployment mounts
	// it. Applying the deployment first would start a task with stale credentials.
	if strings.TrimSpace(preview.SecretYAML) != "" {
		if err := s.applyManifest(ctx, preview.SecretYAML); err != nil {
			return fmt.Errorf("apply runtime secret: %w", err)
		}
	}
	if err := s.applyManifest(ctx, preview.FlinkDeploymentYAML); err != nil {
		return fmt.Errorf("apply flinkdeployment: %w", err)
	}

	if hasCronJobManifest(preview.CronJobYAML) {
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

func (s *KubernetesReleaseService) ApplySchedule(ctx context.Context, configMapYAML string, preview domain.ArtifactPreview) error {
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}

	namespace := preview.Resources.Namespace
	if strings.TrimSpace(namespace) == "" {
		namespace = s.namespace
	}

	if hasCronJobManifest(preview.CronJobYAML) {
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

	if hasCronJobManifest(cronJobYAML) {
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

func loadKubernetesConfig(cfg config.Config) (*rest.Config, error) {
	if inCluster, err := rest.InClusterConfig(); err == nil {
		return inCluster, nil
	}
	if cfg.KubeConfigPath != "" {
		return clientcmd.BuildConfigFromFlags("", cfg.KubeConfigPath)
	}
	return nil, errors.New("neither in-cluster config nor KUBECONFIG is available")
}
