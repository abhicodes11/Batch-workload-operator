package node

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestIsNodeReady(t *testing.T) {
	ready := &corev1.Node{
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
		},
	}
	if !isNodeReady(ready) {
		t.Error("expected ready node to be ready")
	}
	notReady := &corev1.Node{
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionFalse},
			},
		},
	}
	if isNodeReady(notReady) {
		t.Error("expected not-ready node to not be ready")
	}
	noCond := &corev1.Node{}
	if isNodeReady(noCond) {
		t.Error("expected node with no condition to not be ready")
	}
}

func TestSelectNodes_ExplicitNames(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	readyNode := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-ready"},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
		},
	}
	notReadyNode := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-not-ready"},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionFalse},
			},
		},
	}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyNode, notReadyNode).Build()
	sel := &Selector{Client: client}
	ctx := context.Background()

	// Only ready node returned
	names, err := sel.SelectNodes(ctx, []string{"node-ready", "node-not-ready"}, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "node-ready" {
		t.Errorf("expected [node-ready], got %v", names)
	}

	// Limit applied
	names, err = sel.SelectNodes(ctx, []string{"node-ready"}, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Errorf("expected 1 node, got %v", names)
	}

	// Non-existent node skipped
	names, err = sel.SelectNodes(ctx, []string{"node-ready", "nonexistent"}, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Errorf("expected 1 node (nonexistent skipped), got %v", names)
	}
}

func TestSelectNodes_LabelSelector(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	n1 := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "n1", Labels: map[string]string{"region": "us-west"}},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
		},
	}
	n2 := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "n2", Labels: map[string]string{"region": "us-west"}},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
		},
	}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(n1, n2).Build()
	sel := &Selector{Client: client}
	ctx := context.Background()

	names, err := sel.SelectNodes(ctx, nil, map[string]string{"region": "us-west"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 {
		t.Errorf("expected 2 nodes, got %v", names)
	}

	names, err = sel.SelectNodes(ctx, nil, map[string]string{"region": "us-west"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Errorf("expected 1 node (limit 1), got %v", names)
	}
}

func TestSelectNodes_EmptySelector(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	n1 := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "n1"},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
		},
	}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(n1).Build()
	sel := &Selector{Client: client}
	ctx := context.Background()

	names, err := sel.SelectNodes(ctx, nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Errorf("expected 1 node when listing all, got %v", names)
	}
}

func TestGetNode(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	n := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-1"}}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(n).Build()
	sel := &Selector{Client: client}
	ctx := context.Background()

	got, err := sel.GetNode(ctx, "node-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "node-1" {
		t.Errorf("expected node-1, got %s", got.Name)
	}

	_, err = sel.GetNode(ctx, "missing")
	if err == nil {
		t.Error("expected error for missing node")
	}
}

func TestListNodes(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	n := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "n1", Labels: map[string]string{"foo": "bar"}},
	}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(n).Build()
	sel := &Selector{Client: client}
	ctx := context.Background()

	list, err := sel.ListNodes(ctx, map[string]string{"foo": "bar"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		t.Errorf("expected 1 node, got %d", len(list.Items))
	}
}
