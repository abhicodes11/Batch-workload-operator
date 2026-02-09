package workload

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDeployer_ListPodsByPrefix(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	p1 := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "bwl-node1"}}
	p2 := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "bwl-node2"}}
	p3 := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "other-pod"}}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(p1, p2, p3).Build()
	d := &Deployer{Client: client}
	ctx := context.Background()

	pods, err := d.ListPodsByPrefix(ctx, "default", "bwl-")
	if err != nil {
		t.Fatal(err)
	}
	if len(pods) != 2 {
		t.Errorf("expected 2 pods with prefix bwl-, got %d", len(pods))
	}
}

func TestDeployer_DeletePod(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "test-pod"}}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(p).Build()
	d := &Deployer{Client: client}
	ctx := context.Background()

	err := d.DeletePod(ctx, "default", "test-pod")
	if err != nil {
		t.Fatal(err)
	}
	var got corev1.Pod
	err = client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "test-pod"}, &got)
	if err == nil {
		t.Error("expected pod to be deleted")
	}
}

func TestDeployer_Deploy_CreatesPod(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	client := fake.NewClientBuilder().WithScheme(scheme).Build()
	d := &Deployer{Client: client, Timeout: 2 * time.Second}
	ctx := context.Background()

	req := DeployRequest{
		NodeName:   "node-1",
		Namespace:  "default",
		NamePrefix: "bwl",
		Image:      "nginx:latest",
		Command:    []string{"nginx"},
		OwnerRef:   metav1.OwnerReference{APIVersion: "v1", Kind: "BatchWorkload", Name: "bwl", UID: "uid"},
	}
	// Pod will be created but never become Running in fake client unless we simulate status updates.
	// So we expect either success (if we add a reactor) or timeout/failure. For a simple test, create and then
	// immediately check pod exists.
	res := d.Deploy(ctx, req)
	// Without status update, waitForPod will poll until timeout; so we get a failure or timeout.
	// So Success may be false. Just check we don't panic and Pod was created.
	var pod corev1.Pod
	err := client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "bwl-node-1"}, &pod)
	if err != nil {
		t.Fatalf("expected pod to be created: %v", err)
	}
	if pod.Spec.NodeName != "node-1" {
		t.Errorf("expected nodeName node-1, got %s", pod.Spec.NodeName)
	}
	// Result may succeed or fail depending on timing; we only care that Deploy ran.
	_ = res
}
