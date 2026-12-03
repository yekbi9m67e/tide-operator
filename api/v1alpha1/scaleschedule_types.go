// Package v1alpha1 contains the ScaleSchedule API.
//
// A ScaleSchedule declares replica counts that only apply inside scheduled
// windows, so platform teams can express business hours and batch periods
// without embedding them in CI jobs.
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/scheme"
)

var (
	// GroupVersion is the API group served by this repository.
	GroupVersion = schema.GroupVersion{Group: "platform.yekbi9m67e.github.io", Version: "v1alpha1"}

	// SchemeBuilder collects the types for scheme registration.
	SchemeBuilder = &scheme.Builder{GroupVersion: GroupVersion}

	// AddToScheme registers the API types.
	AddToScheme = SchemeBuilder.AddToScheme
)

func init() {
	SchemeBuilder.Register(&ScaleSchedule{}, &ScaleScheduleList{})
}

// ScaleTargetRef points at the workload whose replicas are managed.
// Only kinds that expose spec.replicas are supported (Deployments,
// StatefulSets, and their derivatives).
type ScaleTargetRef struct {
	// APIVersion of the target, for example apps/v1.
	APIVersion string `json:"apiVersion"`

	// Kind of the target, for example Deployment.
	Kind string `json:"kind"`

	// Name of the target in the same namespace as the ScaleSchedule.
	Name string `json:"name"`
}

// ScalingWindow is one interval with a fixed replica count.
//
// Days is a list of short day names (mon..sun) or the groups weekdays,
// weekends, and daily. Start and End are local wall-clock times in "HH:MM".
// End must be later than Start; end-of-day is written as "24:00".
type ScalingWindow struct {
	// Name is a stable label shown in status and events.
	// +kubebuilder:validation:Required
	Name string `json:"name"`

	// Days on which the window opens.
	// +kubebuilder:validation:MinItems=1
	Days []string `json:"days"`

	// Start of the window, "HH:MM".
	// +kubebuilder:validation:Pattern=`^([01][0-9]|2[0-3]):[0-5][0-9]$|^24:00$`
	Start string `json:"start"`

	// End of the window, "HH:MM", exclusive.
	// +kubebuilder:validation:Pattern=`^([01][0-9]|2[0-3]):[0-5][0-9]$|^24:00$`
	End string `json:"end"`

	// Replicas to enforce while the window is open.
	// +kubebuilder:validation:Minimum=0
	Replicas int32 `json:"replicas"`
}

// ScaleScheduleSpec defines the desired replica timeline.
type ScaleScheduleSpec struct {
	// TargetRef identifies the workload to scale.
	TargetRef ScaleTargetRef `json:"targetRef"`

	// TimeZone is an IANA zone such as Europe/Prague. Defaults to UTC.
	// +kubebuilder:default="UTC"
	TimeZone string `json:"timeZone,omitempty"`

	// FallbackReplicas is used whenever no window is open.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:default=1
	FallbackReplicas int32 `json:"fallbackReplicas"`

	// Windows are evaluated together; the highest matching count wins.
	// +kubebuilder:validation:MinItems=1
	Windows []ScalingWindow `json:"windows"`
}

// ScaleScheduleStatus reports what the controller observed.
type ScaleScheduleStatus struct {
	// ObservedGeneration is the spec generation last evaluated.
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// DesiredReplicas is the resolved count for the current minute.
	DesiredReplicas int32 `json:"desiredReplicas"`

	// ActiveWindow names the window that produced DesiredReplicas,
	// empty when the fallback applies.
	ActiveWindow string `json:"activeWindow,omitempty"`

	// LastTransitionTime is when ActiveWindow last changed.
	LastTransitionTime *metav1.Time `json:"lastTransitionTime,omitempty"`

	// Conditions summarise compilation and target errors.
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Target",type=string,JSONPath=`.spec.targetRef.name`
// +kubebuilder:printcolumn:name="Replicas",type=integer,JSONPath=`.status.desiredReplicas`
// +kubebuilder:printcolumn:name="Window",type=string,JSONPath=`.status.activeWindow`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ScaleSchedule is the schema for replica timelines.
type ScaleSchedule struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ScaleScheduleSpec   `json:"spec,omitempty"`
	Status ScaleScheduleStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ScaleScheduleList contains a list of ScaleSchedule.
type ScaleScheduleList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ScaleSchedule `json:"items"`
}

// DeepCopyInto copies the receiver into out.
func (in *ScaleSchedule) DeepCopyInto(out *ScaleSchedule) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy produces a deep copy.
func (in *ScaleSchedule) DeepCopy() *ScaleSchedule {
	if in == nil {
		return nil
	}
	out := new(ScaleSchedule)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject implements runtime.Object.
func (in *ScaleSchedule) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *ScaleScheduleList) DeepCopyInto(out *ScaleScheduleList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]ScaleSchedule, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

// DeepCopy produces a deep copy.
func (in *ScaleScheduleList) DeepCopy() *ScaleScheduleList {
	if in == nil {
		return nil
	}
	out := new(ScaleScheduleList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject implements runtime.Object.
func (in *ScaleScheduleList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *ScaleScheduleSpec) DeepCopyInto(out *ScaleScheduleSpec) {
	*out = *in
	out.TargetRef = in.TargetRef
	if in.Windows != nil {
		out.Windows = make([]ScalingWindow, len(in.Windows))
		for i := range in.Windows {
			in.Windows[i].DeepCopyInto(&out.Windows[i])
		}
	}
}

// DeepCopy produces a deep copy.
func (in *ScaleScheduleSpec) DeepCopy() *ScaleScheduleSpec {
	if in == nil {
		return nil
	}
	out := new(ScaleScheduleSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into out.
func (in *ScalingWindow) DeepCopyInto(out *ScalingWindow) {
	*out = *in
	if in.Days != nil {
		out.Days = make([]string, len(in.Days))
		copy(out.Days, in.Days)
	}
}

// DeepCopyInto copies the receiver into out.
func (in *ScaleScheduleStatus) DeepCopyInto(out *ScaleScheduleStatus) {
	*out = *in
	if in.LastTransitionTime != nil {
		in, out := &in.LastTransitionTime, &out.LastTransitionTime
		*out = (*in).DeepCopy()
	}
	if in.Conditions != nil {
		out.Conditions = make([]metav1.Condition, len(in.Conditions))
		for i := range in.Conditions {
			in.Conditions[i].DeepCopyInto(&out.Conditions[i])
		}
	}
}
