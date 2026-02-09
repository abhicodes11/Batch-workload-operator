/*
Owned by abhicodes11.
*/

package controllers

import (
	"context"
	"fmt"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	batchv1alpha1 "github.com/example/batch-workload-operator/api/v1alpha1"
	"github.com/example/batch-workload-operator/pkg/batch"
	"github.com/example/batch-workload-operator/pkg/node"
	"github.com/example/batch-workload-operator/pkg/workload"
)

const (
	batchWorkloadFinalizer = "batch.example.com/finalizer"
	retryAnnotation        = "batch.example.com/retry"
)

// BatchWorkloadReconciler reconciles a BatchWorkload object
type BatchWorkloadReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

//+kubebuilder:rbac:groups=batch.example.com,resources=batchworkloads,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=batch.example.com,resources=batchworkloads/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=batch.example.com,resources=batchworkloads/finalizers,verbs=update
//+kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch
//+kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// Reconcile is part of the main Kubernetes reconciliation loop.
func (r *BatchWorkloadReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := logr.FromContext(ctx)

	var bw batchv1alpha1.BatchWorkload
	if err := r.Get(ctx, req.NamespacedName, &bw); err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// Handle deletion: remove finalizer after cleaning up Pods
	if !bw.ObjectMeta.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(&bw, batchWorkloadFinalizer) {
			if err := r.deleteOwnedPods(ctx, &bw); err != nil {
				return ctrl.Result{}, err
			}
			controllerutil.RemoveFinalizer(&bw, batchWorkloadFinalizer)
			if err := r.Update(ctx, &bw); err != nil {
				return ctrl.Result{}, err
			}
			r.Recorder.Event(&bw, corev1.EventTypeNormal, "Deleted", "BatchWorkload deleted, pods cleaned up")
		}
		return ctrl.Result{}, nil
	}

	if !controllerutil.ContainsFinalizer(&bw, batchWorkloadFinalizer) {
		controllerutil.AddFinalizer(&bw, batchWorkloadFinalizer)
		if err := r.Update(ctx, &bw); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	// Already in a terminal state and spec unchanged — skip unless retry requested
	if bw.Status.Phase == batchv1alpha1.PhaseSucceeded || bw.Status.Phase == batchv1alpha1.PhaseFailed {
		if _, retry := bw.Annotations[retryAnnotation]; !retry {
			return ctrl.Result{}, nil
		}
		// Clear retry annotation and reset status for retry
		delete(bw.Annotations, retryAnnotation)
		bw.Status = batchv1alpha1.BatchWorkloadStatus{Phase: batchv1alpha1.PhasePending}
		if err := r.Update(ctx, &bw); err != nil {
			return ctrl.Result{}, err
		}
		r.Recorder.Event(&bw, corev1.EventTypeNormal, "Retry", "Manual retry requested")
		return ctrl.Result{Requeue: true}, nil
	}

	return r.reconcileBatchWorkload(ctx, &bw, logger)
}

func (r *BatchWorkloadReconciler) reconcileBatchWorkload(ctx context.Context, bw *batchv1alpha1.BatchWorkload, logger logr.Logger) (ctrl.Result, error) {
	spec := &bw.Spec
	limit := int(spec.Replicas)
	if limit <= 0 {
		limit = 1
	}

	sel := &node.Selector{Client: r.Client}
	targetNodes, err := sel.SelectNodes(ctx, spec.NodeNames, spec.NodeSelector, limit)
	if err != nil {
		r.setCondition(bw, "SelectionFailed", metav1.ConditionFalse, "NodeSelectionFailed", err.Error())
		r.updateStatusPhase(bw, batchv1alpha1.PhaseFailed)
		_ = r.Status().Update(ctx, bw)
		r.Recorder.Event(bw, corev1.EventTypeWarning, "SelectionFailed", err.Error())
		return ctrl.Result{}, err
	}

	if len(targetNodes) == 0 {
		r.setCondition(bw, "NoNodes", metav1.ConditionFalse, "NoMatchingNodes", "no ready nodes matched selector")
		r.updateStatusPhase(bw, batchv1alpha1.PhaseFailed)
		_ = r.Status().Update(ctx, bw)
		r.Recorder.Event(bw, corev1.EventTypeWarning, "NoNodes", "no matching ready nodes")
		return ctrl.Result{}, nil
	}

	timeout, _ := parseDuration(spec.Timeout)
	if timeout == 0 {
		timeout = 5 * time.Minute
	}

	bw.Status.ObservedGeneration = bw.Generation
	bw.Status.TotalNodes = int32(len(targetNodes))
	bw.Status.Phase = batchv1alpha1.PhaseRunning
	if bw.Status.StartTime == nil {
		bw.Status.StartTime = &metav1.Time{Time: time.Now()}
	}
	bw.Status.NodeStatus = make([]batchv1alpha1.NodeStatus, 0, len(targetNodes))
	for _, n := range targetNodes {
		bw.Status.NodeStatus = append(bw.Status.NodeStatus, batchv1alpha1.NodeStatus{
			NodeName: n,
			Phase:    batchv1alpha1.PhasePending,
		})
	}
	if err := r.Status().Update(ctx, bw); err != nil {
		return ctrl.Result{}, err
	}
	r.Recorder.Event(bw, corev1.EventTypeNormal, "Started", fmt.Sprintf("Processing %d nodes", len(targetNodes)))

	ownerRef := metav1.OwnerReference{
		APIVersion: bw.APIVersion,
		Kind:       bw.Kind,
		Name:       bw.Name,
		UID:        bw.UID,
	}
	deployer := &workload.Deployer{Client: r.Client, Timeout: timeout}

	jobs := make([]batch.Job, 0, len(targetNodes))
	for _, n := range targetNodes {
		jobs = append(jobs, batch.Job{ID: n, Data: n})
	}

	proc := &batch.Processor{
		Concurrency: int(spec.BatchSize),
		Timeout:     timeout,
		Logger:      logger,
	}
	if spec.BatchSize <= 0 {
		proc.Concurrency = 1
	}

	results := proc.ProcessWithRetry(ctx, jobs, 3, 2*time.Second, func(ctx context.Context, job batch.Job) batch.Result {
		req := workload.DeployRequest{
			NodeName:   job.ID,
			Namespace:  bw.Namespace,
			NamePrefix: bw.Name,
			Image:      spec.Image,
			Command:    spec.Command,
			Args:       spec.Args,
			OwnerRef:   ownerRef,
		}
		res := deployer.Deploy(ctx, req)
		errMsg := ""
		if res.Error != nil {
			errMsg = res.Error.Error()
		}
		return batch.Result{JobID: job.ID, Success: res.Success, Error: res.Error, Data: res}
	})

	// Build status from results
	nodeStatusMap := make(map[string]*batchv1alpha1.NodeStatus)
	for i := range bw.Status.NodeStatus {
		ns := &bw.Status.NodeStatus[i]
		nodeStatusMap[ns.NodeName] = ns
	}
	now := metav1.Now()
	var succeeded, failed int32
	for _, res := range results {
		ns, ok := nodeStatusMap[res.JobID]
		if !ok {
			continue
		}
		ns.LastTransitionTime = &now
		if res.Success {
			ns.Phase = batchv1alpha1.PhaseSucceeded
			if dr, ok := res.Data.(workload.DeployResult); ok {
				ns.PodName = dr.PodName
			}
			succeeded++
		} else {
			ns.Phase = batchv1alpha1.PhaseFailed
			if res.Error != nil {
				ns.Message = res.Error.Error()
			}
			failed++
		}
	}
	// Any node not in results stays Pending
	for _, ns := range nodeStatusMap {
		if ns.Phase == batchv1alpha1.PhasePending {
			// Might have been skipped due to context cancel
			ns.Phase = batchv1alpha1.PhaseFailed
			ns.Message = "not processed (timeout or cancelled)"
			failed++
		}
	}

	bw.Status.SucceededNodes = succeeded
	bw.Status.FailedNodes = failed
	bw.Status.PendingNodes = bw.Status.TotalNodes - succeeded - failed
	if bw.Status.PendingNodes < 0 {
		bw.Status.PendingNodes = 0
	}

	phase := batchv1alpha1.PhaseSucceeded
	if failed > 0 {
		phase = batchv1alpha1.PhaseFailed
		r.setCondition(bw, "PartialFailure", metav1.ConditionTrue, "SomeNodesFailed", fmt.Sprintf("%d node(s) failed", failed))
		r.Recorder.Event(bw, corev1.EventTypeWarning, "PartialFailure", fmt.Sprintf("%d node(s) failed", failed))
	} else {
		r.setCondition(bw, "Ready", metav1.ConditionTrue, "AllNodesSucceeded", "all nodes deployed successfully")
		r.Recorder.Event(bw, corev1.EventTypeNormal, "Succeeded", "all nodes deployed successfully")
	}
	bw.Status.Phase = phase
	bw.Status.CompletionTime = &now
	if err := r.Status().Update(ctx, bw); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *BatchWorkloadReconciler) setCondition(bw *batchv1alpha1.BatchWorkload, condType string, status metav1.ConditionStatus, reason, message string) {
	now := metav1.Now()
	for i := range bw.Status.Conditions {
		if bw.Status.Conditions[i].Type == condType {
			bw.Status.Conditions[i].Status = status
			bw.Status.Conditions[i].Reason = reason
			bw.Status.Conditions[i].Message = message
			bw.Status.Conditions[i].LastTransitionTime = now
			return
		}
	}
	bw.Status.Conditions = append(bw.Status.Conditions, metav1.Condition{
		Type:               condType,
		Status:             status,
		Reason:             reason,
		Message:            message,
		LastTransitionTime: now,
	})
}

func (r *BatchWorkloadReconciler) updateStatusPhase(bw *batchv1alpha1.BatchWorkload, phase batchv1alpha1.BatchWorkloadPhase) {
	bw.Status.Phase = phase
	bw.Status.CompletionTime = &metav1.Time{Time: time.Now()}
}

func (r *BatchWorkloadReconciler) deleteOwnedPods(ctx context.Context, bw *batchv1alpha1.BatchWorkload) error {
	deployer := &workload.Deployer{Client: r.Client}
	pods, err := deployer.ListPodsByPrefix(ctx, bw.Namespace, bw.Name+"-")
	if err != nil {
		return err
	}
	for _, p := range pods {
		if err := deployer.DeletePod(ctx, p.Namespace, p.Name); err != nil {
			return err
		}
	}
	return nil
}

func parseDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	return time.ParseDuration(s)
}

// SetupWithManager sets up the controller with the Manager.
func (r *BatchWorkloadReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if r.Recorder == nil {
		r.Recorder = mgr.GetEventRecorderFor("batchworkload-controller")
	}
	return ctrl.NewControllerManagedBy(mgr).
		For(&batchv1alpha1.BatchWorkload{}).
		Complete(r)
}

// RequeueResult is used by tests.
func RequeueResult(err error) (reconcile.Result, error) {
	return reconcile.Result{Requeue: true}, err
}
