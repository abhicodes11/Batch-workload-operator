/*
Owned by abhicodes11.
*/

package workload

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// DeployRequest specifies what to deploy on a node.
type DeployRequest struct {
	NodeName   string
	Namespace  string
	NamePrefix string
	Image      string
	Command    []string
	Args       []string
	OwnerRef   metav1.OwnerReference
}

// DeployResult is the outcome of a single deployment.
type DeployResult struct {
	NodeName string
	PodName  string
	Success  bool
	Error    error
}

// Deployer creates and monitors Pods on specific nodes.
type Deployer struct {
	Client  client.Client
	Timeout time.Duration
}

// Deploy creates a Pod on the given node and waits until it is Running or fails.
func (d *Deployer) Deploy(ctx context.Context, req DeployRequest) DeployResult {
	logger := log.FromContext(ctx).WithValues("node", req.NodeName)

	podName := req.NamePrefix + "-" + req.NodeName
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: req.Namespace,
			Name:      podName,
			OwnerReferences: []metav1.OwnerReference{
				req.OwnerRef,
			},
		},
		Spec: corev1.PodSpec{
			NodeName: req.NodeName,
			Containers: []corev1.Container{
				{
					Name:    "workload",
					Image:   req.Image,
					Command: req.Command,
					Args:    req.Args,
				},
			},
			RestartPolicy: corev1.RestartPolicyOnFailure,
		},
	}

	if err := d.Client.Create(ctx, pod); err != nil {
		if errors.IsAlreadyExists(err) {
			// Pod already exists; check its status
			var existing corev1.Pod
			if getErr := d.Client.Get(ctx, client.ObjectKey{Namespace: req.Namespace, Name: podName}, &existing); getErr != nil {
				return DeployResult{NodeName: req.NodeName, Success: false, Error: getErr}
			}
			return d.waitForPod(ctx, &existing, req.NodeName)
		}
		return DeployResult{NodeName: req.NodeName, Success: false, Error: fmt.Errorf("create pod: %w", err)}
	}

	return d.waitForPod(ctx, pod, req.NodeName)
}

func (d *Deployer) waitForPod(ctx context.Context, pod *corev1.Pod, nodeName string) DeployResult {
	timeout := d.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(timeout)
	} else if time.Until(deadline) < timeout {
		timeout = time.Until(deadline)
	}

	key := client.ObjectKeyFromObject(pod)
	var lastPhase corev1.PodPhase
	err := wait.PollUntilContextTimeout(ctx, 2*time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		var current corev1.Pod
		if err := d.Client.Get(ctx, key, &current); err != nil {
			if errors.IsNotFound(err) {
				return false, fmt.Errorf("pod was deleted")
			}
			return false, err
		}
		lastPhase = current.Status.Phase
		switch current.Status.Phase {
		case corev1.PodRunning:
			return true, nil
		case corev1.PodSucceeded:
			return true, nil
		case corev1.PodFailed:
			msg := "pod failed"
			if len(current.Status.ContainerStatuses) > 0 && current.Status.ContainerStatuses[0].State.Terminated != nil {
				msg = current.Status.ContainerStatuses[0].State.Terminated.Message
			}
			return true, fmt.Errorf("%s", msg)
		default:
			return false, nil
		}
	})

	if err != nil {
		return DeployResult{
			NodeName: nodeName,
			PodName:  pod.Name,
			Success:  false,
			Error:    err,
		}
	}
	success := lastPhase == corev1.PodRunning || lastPhase == corev1.PodSucceeded
	return DeployResult{
		NodeName: nodeName,
		PodName:  pod.Name,
		Success:  success,
	}
}

// DeletePod removes a Pod (e.g. on workload deletion).
func (d *Deployer) DeletePod(ctx context.Context, namespace, name string) error {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name},
	}
	if err := d.Client.Delete(ctx, pod); err != nil && !errors.IsNotFound(err) {
		return err
	}
	return nil
}

// ListPodsByPrefix lists Pods in a namespace with the given name prefix (for cleanup).
func (d *Deployer) ListPodsByPrefix(ctx context.Context, namespace, prefix string) ([]corev1.Pod, error) {
	list := &corev1.PodList{}
	if err := d.Client.List(ctx, list, client.InNamespace(namespace)); err != nil {
		return nil, err
	}
	var out []corev1.Pod
	for i := range list.Items {
		p := &list.Items[i]
		if strings.HasPrefix(p.Name, prefix) {
			out = append(out, *p)
		}
	}
	return out, nil
}
