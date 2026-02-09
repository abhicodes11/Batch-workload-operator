package controllers

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	batchv1alpha1 "github.com/example/batch-workload-operator/api/v1alpha1"
)

func TestParseDuration(t *testing.T) {
	d, err := parseDuration("60s")
	if err != nil {
		t.Fatal(err)
	}
	if d != 60*1e9 {
		t.Errorf("expected 60s, got %v", d)
	}
	d, err = parseDuration("")
	if err != nil || d != 0 {
		t.Errorf("expected 0, nil for empty string, got %v %v", d, err)
	}
}

func TestBatchWorkloadReconciler_Reconcile_NotFound(t *testing.T) {
	sch := runtime.NewScheme()
	_ = batchv1alpha1.AddToScheme(sch)
	_ = corev1.AddToScheme(sch)
	cl := fake.NewClientBuilder().WithScheme(sch).Build()
	r := &BatchWorkloadReconciler{Client: cl, Scheme: sch}

	result, err := r.Reconcile(context.Background(), reconcile.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Requeue {
		t.Error("expected no requeue when resource not found")
	}
}

func TestBatchWorkloadReconciler_Reconcile_AddsFinalizer(t *testing.T) {
	sch := runtime.NewScheme()
	_ = batchv1alpha1.AddToScheme(sch)
	_ = corev1.AddToScheme(sch)
	bw := &batchv1alpha1.BatchWorkload{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
		Spec: batchv1alpha1.BatchWorkloadSpec{
			Replicas: 1,
			Image:    "nginx:latest",
		},
	}
	cl := fake.NewClientBuilder().WithScheme(sch).WithObjects(bw).Build()
	r := &BatchWorkloadReconciler{Client: cl, Scheme: sch}

	_, _ = r.Reconcile(context.Background(), reconcile.Request{NamespacedName: client.ObjectKey{Namespace: bw.Namespace, Name: bw.Name}})

	var updated batchv1alpha1.BatchWorkload
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: bw.Namespace, Name: bw.Name}, &updated)
	if !containsFinalizer(updated.Finalizers, batchWorkloadFinalizer) {
		t.Error("expected finalizer to be added")
	}
}

func TestSetCondition(t *testing.T) {
	bw := &batchv1alpha1.BatchWorkload{Status: batchv1alpha1.BatchWorkloadStatus{}}
	r := &BatchWorkloadReconciler{}
	r.setCondition(bw, "Ready", metav1.ConditionTrue, "Reason", "message")
	if len(bw.Status.Conditions) != 1 {
		t.Fatalf("expected 1 condition, got %d", len(bw.Status.Conditions))
	}
	if bw.Status.Conditions[0].Type != "Ready" || bw.Status.Conditions[0].Status != metav1.ConditionTrue {
		t.Errorf("unexpected condition: %+v", bw.Status.Conditions[0])
	}
	r.setCondition(bw, "Ready", metav1.ConditionFalse, "Reason2", "msg2")
	if len(bw.Status.Conditions) != 1 {
		t.Fatalf("expected still 1 condition, got %d", len(bw.Status.Conditions))
	}
	if bw.Status.Conditions[0].Status != metav1.ConditionFalse {
		t.Errorf("expected condition updated to False, got %s", bw.Status.Conditions[0].Status)
	}
}

func containsFinalizer(list []string, s string) bool {
	for _, f := range list {
		if f == s {
			return true
		}
	}
	return false
}

func init() {
	_ = batchv1alpha1.AddToScheme(scheme.Scheme)
}
