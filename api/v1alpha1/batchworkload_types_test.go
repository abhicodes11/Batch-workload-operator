package v1alpha1

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestBatchWorkload_DeepCopy(t *testing.T) {
	bw := &BatchWorkload{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
		Spec: BatchWorkloadSpec{
			Replicas:  2,
			Image:     "nginx",
			BatchSize: 1,
			NodeSelector: map[string]string{"region": "us-west"},
		},
		Status: BatchWorkloadStatus{
			Phase:          PhaseRunning,
			TotalNodes:     2,
			SucceededNodes: 1,
		},
	}
	cp := bw.DeepCopy()
	if cp == bw {
		t.Fatal("DeepCopy should return a different pointer")
	}
	if cp.Spec.Replicas != bw.Spec.Replicas {
		t.Errorf("expected Replicas %d, got %d", bw.Spec.Replicas, cp.Spec.Replicas)
	}
	if cp.Status.Phase != bw.Status.Phase {
		t.Errorf("expected Phase %s, got %s", bw.Status.Phase, cp.Status.Phase)
	}
	cp.Spec.Replicas = 5
	if bw.Spec.Replicas == 5 {
		t.Error("original should be unchanged")
	}
}

func TestBatchWorkloadList_DeepCopy(t *testing.T) {
	list := &BatchWorkloadList{
		Items: []BatchWorkload{
			{ObjectMeta: metav1.ObjectMeta{Name: "a"}},
		},
	}
	cp := list.DeepCopy()
	if len(cp.Items) != 1 || cp.Items[0].Name != "a" {
		t.Errorf("expected 1 item with name a, got %+v", cp.Items)
	}
}

func TestPhaseConstants(t *testing.T) {
	if PhasePending != "Pending" || PhaseRunning != "Running" || PhaseSucceeded != "Succeeded" || PhaseFailed != "Failed" {
		t.Error("phase constants have unexpected values")
	}
}
