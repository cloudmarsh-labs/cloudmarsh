package service

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
)

func TestReadConfigMapDataReadsSelectedKey(t *testing.T) {
	client := kubernetesfake.NewSimpleClientset(&corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "trino-acl", Namespace: "trino"},
		Data:       map[string]string{"access-control.json": `{"catalogs":[]}`},
	})
	service := &KubernetesReleaseService{core: client, namespace: "lakehouse"}
	data, err := service.ReadConfigMapData(context.Background(), "trino", "trino-acl", "access-control.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"catalogs":[]}` {
		t.Fatalf("ConfigMap data = %q", data)
	}
}
