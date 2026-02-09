/*
Owned by abhicodes11.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// BatchWorkloadSpec defines the desired state of BatchWorkload
type BatchWorkloadSpec struct {
	// Replicas is the number of workload instances to deploy across nodes.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=1000
	Replicas int32 `json:"replicas"`

	// NodeSelector is a map of label key-value pairs to select target nodes.
	// If empty, all ready nodes may be selected (subject to Replicas).
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`

	// NodeNames is an explicit list of node names to target. If set, takes precedence over NodeSelector.
	// +optional
	NodeNames []string `json:"nodeNames,omitempty"`

	// Image is the container image to run on each node.
	// +kubebuilder:validation:Required
	Image string `json:"image"`

	// Command is the command to execute in the container.
	// +optional
	Command []string `json:"command,omitempty"`

	// Args are arguments to the command.
	// +optional
	Args []string `json:"args,omitempty"`

	// BatchSize is how many nodes to process concurrently.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	// +kubebuilder:default=1
	BatchSize int32 `json:"batchSize,omitempty"`

	// Timeout is the timeout for each node operation (e.g. "60s", "5m").
	// +kubebuilder:validation:Pattern="^([0-9]+(\\.[0-9]+)?(s|m|h)|0)$"
	// +optional
	Timeout string `json:"timeout,omitempty"`
}

// BatchWorkloadPhase represents the current phase of the batch operation.
// +kubebuilder:validation:Enum=Pending;Running;Succeeded;Failed
type BatchWorkloadPhase string

const (
	PhasePending   BatchWorkloadPhase = "Pending"
	PhaseRunning   BatchWorkloadPhase = "Running"
	PhaseSucceeded BatchWorkloadPhase = "Succeeded"
	PhaseFailed    BatchWorkloadPhase = "Failed"
)

// NodeStatus tracks the status of workload deployment on a single node.
type NodeStatus struct {
	// NodeName is the name of the node.
	NodeName string `json:"nodeName"`

	// Phase is the current phase for this node (Pending/Running/Succeeded/Failed).
	Phase BatchWorkloadPhase `json:"phase"`

	// Message contains human-readable details (e.g. error message).
	// +optional
	Message string `json:"message,omitempty"`

	// LastTransitionTime is when the status last changed.
	// +optional
	LastTransitionTime *metav1.Time `json:"lastTransitionTime,omitempty"`

	// PodName is the name of the Pod created on this node (if any).
	// +optional
	PodName string `json:"podName,omitempty"`
}

// BatchWorkloadStatus defines the observed state of BatchWorkload
type BatchWorkloadStatus struct {
	// Phase is the current operation phase (Pending/Running/Succeeded/Failed).
	Phase BatchWorkloadPhase `json:"phase"`

	// TotalNodes is the total number of nodes selected for this workload.
	// +optional
	TotalNodes int32 `json:"totalNodes,omitempty"`

	// SucceededNodes is the number of nodes where deployment succeeded.
	// +optional
	SucceededNodes int32 `json:"succeededNodes,omitempty"`

	// FailedNodes is the number of nodes where deployment failed.
	// +optional
	FailedNodes int32 `json:"failedNodes,omitempty"`

	// PendingNodes is the number of nodes not yet processed.
	// +optional
	PendingNodes int32 `json:"pendingNodes,omitempty"`

	// NodeStatus is per-node status tracking.
	// +optional
	NodeStatus []NodeStatus `json:"nodeStatus,omitempty"`

	// Conditions represent the latest available observations of the workload state.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the most recent generation observed by the controller.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// StartTime is when the batch processing started.
	// +optional
	StartTime *metav1.Time `json:"startTime,omitempty"`

	// CompletionTime is when the batch processing completed (success or failure).
	// +optional
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=bwl
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Total",type=integer,JSONPath=`.status.totalNodes`
// +kubebuilder:printcolumn:name="Succeeded",type=integer,JSONPath=`.status.succeededNodes`
// +kubebuilder:printcolumn:name="Failed",type=integer,JSONPath=`.status.failedNodes`
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// BatchWorkload is the Schema for the batchworkloads API
type BatchWorkload struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   BatchWorkloadSpec   `json:"spec,omitempty"`
	Status BatchWorkloadStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// BatchWorkloadList contains a list of BatchWorkload
type BatchWorkloadList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []BatchWorkload `json:"items"`
}

func init() {
	SchemeBuilder.Register(&BatchWorkload{}, &BatchWorkloadList{})
}
