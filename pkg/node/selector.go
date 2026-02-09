/*
Owned by abhicodes11.
*/

package node

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// Selector selects target nodes for batch workload deployment.
type Selector struct {
	Client client.Client
}

// SelectNodes returns a list of node names to deploy the workload to.
// It supports:
// - Explicit node names (spec.nodeNames) — takes precedence
// - Label selector (spec.nodeSelector) — filters by labels
// - Only ready nodes are included (NodeReady condition)
// The returned list is limited to at most `limit` nodes (e.g. spec.replicas).
func (s *Selector) SelectNodes(ctx context.Context, nodeNames []string, nodeSelector map[string]string, limit int) ([]string, error) {
	logger := log.FromContext(ctx)

	var nodes *corev1.NodeList
	if len(nodeNames) > 0 {
		// Explicit node names: fetch and validate each node
		names := make([]string, 0, len(nodeNames))
		for _, name := range nodeNames {
			var node corev1.Node
			if err := s.Client.Get(ctx, client.ObjectKey{Name: name}, &node); err != nil {
				if errors.IsNotFound(err) {
					logger.Info("node not found, skipping", "node", name)
					continue
				}
				return nil, fmt.Errorf("get node %q: %w", name, err)
			}
			if !isNodeReady(&node) {
				logger.Info("node not ready, skipping", "node", name)
				continue
			}
			names = append(names, name)
		}
		if limit > 0 && len(names) > limit {
			names = names[:limit]
		}
		return names, nil
	}

	// List by label selector
	sel := labels.NewSelector()
	for k, v := range nodeSelector {
		req, err := labels.NewRequirement(k, selection.Equals, []string{v})
		if err != nil {
			return nil, fmt.Errorf("invalid node selector %s=%s: %w", k, v, err)
		}
		sel = sel.Add(*req)
	}

	opts := []client.ListOption{}
	if sel.Empty() {
		nodes = &corev1.NodeList{}
		if err := s.Client.List(ctx, nodes); err != nil {
			return nil, fmt.Errorf("list nodes: %w", err)
		}
	} else {
		nodes = &corev1.NodeList{}
		if err := s.Client.List(ctx, nodes, client.MatchingLabelsSelector{Selector: sel}); err != nil {
			return nil, fmt.Errorf("list nodes with selector: %w", err)
		}
	}

	ready := make([]string, 0, len(nodes.Items))
	for i := range nodes.Items {
		node := &nodes.Items[i]
		if !isNodeReady(node) {
			continue
		}
		ready = append(ready, node.Name)
	}
	if limit > 0 && len(ready) > limit {
		ready = ready[:limit]
	}
	return ready, nil
}

// isNodeReady returns true if the node has NodeReady condition with status True.
func isNodeReady(node *corev1.Node) bool {
	for _, c := range node.Status.Conditions {
		if c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

// GetNode returns a node by name; used for validation.
func (s *Selector) GetNode(ctx context.Context, name string) (*corev1.Node, error) {
	var node corev1.Node
	if err := s.Client.Get(ctx, client.ObjectKey{Name: name}, &node); err != nil {
		return nil, err
	}
	return &node, nil
}

// ListNodes is a convenience that lists nodes with optional label selector (for tests).
func (s *Selector) ListNodes(ctx context.Context, nodeSelector map[string]string) (*corev1.NodeList, error) {
	opts := []client.ListOption{}
	if len(nodeSelector) > 0 {
		opts = append(opts, client.MatchingLabels(nodeSelector))
	}
	list := &corev1.NodeList{}
	if err := s.Client.List(ctx, list, opts...); err != nil {
		return nil, err
	}
	return list, nil
}
