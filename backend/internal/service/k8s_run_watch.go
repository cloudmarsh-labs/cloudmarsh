package service

import (
	"context"
	"fmt"
	"sync"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/tools/cache"
)

const (
	managedRunResourceSelector = "app.kubernetes.io/part-of=lakehouse-platform,app.kubernetes.io/managed-by=lakehouse-platform-api"
	managedRunJobIDLabel       = "lakehouse-platform/job-id"
)

type KubernetesRunResourceEvent struct {
	Type            watch.EventType
	Kind            string
	Namespace       string
	Name            string
	JobID           string
	ResourceVersion string
}

// WatchRunResources performs the initial Kubernetes list and then keeps the
// watches alive through client-go reflectors. Existing polling remains the
// fallback when a resource is missing labels or a watch temporarily fails.
func (s *KubernetesReleaseService) WatchRunResources(
	ctx context.Context,
	handler func(KubernetesRunResourceEvent),
) error {
	if s == nil {
		return nil
	}
	if s.initErr != nil {
		return fmt.Errorf("kubernetes client unavailable: %w", s.initErr)
	}
	if s.core == nil || s.client == nil {
		return fmt.Errorf("kubernetes clients are not initialized")
	}
	if handler == nil {
		return nil
	}

	namespace := s.namespace
	informers := []cache.SharedIndexInformer{
		newManagedJobInformer(ctx, s, namespace),
		newManagedCronJobInformer(ctx, s, namespace),
		newManagedFlinkDeploymentInformer(ctx, s, namespace),
	}
	kinds := []string{"Job", "CronJob", "FlinkDeployment"}
	for index, informer := range informers {
		kind := kinds[index]
		_, err := informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
			AddFunc: func(object any) {
				emitKubernetesRunResourceEvent(handler, watch.Added, kind, object)
			},
			UpdateFunc: func(_ any, current any) {
				emitKubernetesRunResourceEvent(handler, watch.Modified, kind, current)
			},
			DeleteFunc: func(object any) {
				emitKubernetesRunResourceEvent(handler, watch.Deleted, kind, object)
			},
		})
		if err != nil {
			return fmt.Errorf("register %s watch handler: %w", kind, err)
		}
	}

	var waitGroup sync.WaitGroup
	for _, informer := range informers {
		informer := informer
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			informer.Run(ctx.Done())
		}()
	}

	<-ctx.Done()
	waitGroup.Wait()
	return nil
}

func newManagedJobInformer(
	ctx context.Context,
	service *KubernetesReleaseService,
	namespace string,
) cache.SharedIndexInformer {
	listWatch := &cache.ListWatch{
		ListFunc: func(options metav1.ListOptions) (runtime.Object, error) {
			options.LabelSelector = managedRunResourceSelector
			return service.core.BatchV1().Jobs(namespace).List(ctx, options)
		},
		WatchFunc: func(options metav1.ListOptions) (watch.Interface, error) {
			options.LabelSelector = managedRunResourceSelector
			return service.core.BatchV1().Jobs(namespace).Watch(ctx, options)
		},
	}
	return cache.NewSharedIndexInformer(listWatch, &batchv1.Job{}, 0, cache.Indexers{})
}

func newManagedCronJobInformer(
	ctx context.Context,
	service *KubernetesReleaseService,
	namespace string,
) cache.SharedIndexInformer {
	listWatch := &cache.ListWatch{
		ListFunc: func(options metav1.ListOptions) (runtime.Object, error) {
			options.LabelSelector = managedRunResourceSelector
			return service.core.BatchV1().CronJobs(namespace).List(ctx, options)
		},
		WatchFunc: func(options metav1.ListOptions) (watch.Interface, error) {
			options.LabelSelector = managedRunResourceSelector
			return service.core.BatchV1().CronJobs(namespace).Watch(ctx, options)
		},
	}
	return cache.NewSharedIndexInformer(listWatch, &batchv1.CronJob{}, 0, cache.Indexers{})
}

func newManagedFlinkDeploymentInformer(
	ctx context.Context,
	service *KubernetesReleaseService,
	namespace string,
) cache.SharedIndexInformer {
	resource := schema.GroupVersionResource{
		Group:    "flink.apache.org",
		Version:  "v1beta1",
		Resource: "flinkdeployments",
	}
	deployments := service.client.Resource(resource).Namespace(namespace)
	listWatch := &cache.ListWatch{
		ListFunc: func(options metav1.ListOptions) (runtime.Object, error) {
			options.LabelSelector = managedRunResourceSelector
			return deployments.List(ctx, options)
		},
		WatchFunc: func(options metav1.ListOptions) (watch.Interface, error) {
			options.LabelSelector = managedRunResourceSelector
			return deployments.Watch(ctx, options)
		},
	}
	return cache.NewSharedIndexInformer(listWatch, &unstructured.Unstructured{}, 0, cache.Indexers{})
}

func emitKubernetesRunResourceEvent(
	handler func(KubernetesRunResourceEvent),
	eventType watch.EventType,
	kind string,
	object any,
) {
	metadata, ok := kubernetesObjectMeta(object)
	if !ok {
		return
	}
	jobID := metadata.GetLabels()[managedRunJobIDLabel]
	if jobID == "" {
		return
	}
	handler(KubernetesRunResourceEvent{
		Type:            eventType,
		Kind:            kind,
		Namespace:       metadata.GetNamespace(),
		Name:            metadata.GetName(),
		JobID:           jobID,
		ResourceVersion: metadata.GetResourceVersion(),
	})
}

func kubernetesObjectMeta(object any) (metav1.Object, bool) {
	if tombstone, ok := object.(cache.DeletedFinalStateUnknown); ok {
		object = tombstone.Obj
	}
	metadata, ok := object.(metav1.Object)
	return metadata, ok
}
