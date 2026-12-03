package controller

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	platformv1alpha1 "github.com/yekbi9m67e/tide-operator/api/v1alpha1"
	"github.com/yekbi9m67e/tide-operator/internal/scaling"
)

// ConditionScheduled is set once the window list compiles.
const ConditionScheduled = "Scheduled"

// Reconciler enforces the replica timeline of one ScaleSchedule.
type Reconciler struct {
	client.Client

	// Clock is replaceable in tests. Nil means time.Now.
	Clock func() time.Time
}

// +kubebuilder:rbac:groups=platform.yekbi9m67e.github.io,resources=scaleschedules,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=platform.yekbi9m67e.github.io,resources=scaleschedules/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=platform.yekbi9m67e.github.io,resources=scaleschedules/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments;statefulsets,verbs=get;list;watch;update;patch

// Reconcile resolves the current window and applies the result to the target.
func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var schedule platformv1alpha1.ScaleSchedule
	if err := r.Get(ctx, req.NamespacedName, &schedule); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !schedule.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	location := time.UTC
	if zone := schedule.Spec.TimeZone; zone != "" {
		loaded, err := time.LoadLocation(zone)
		if err != nil {
			logger.Error(err, "unknown time zone", "timeZone", zone)
			return r.finish(ctx, &schedule, err)
		}
		location = loaded
	}

	windows, err := scaling.Compile(schedule.Spec.Windows)
	if err != nil {
		logger.Error(err, "invalid schedule")
		return r.finish(ctx, &schedule, err)
	}

	now := r.now()
	target := scaling.Resolve(windows, schedule.Spec.FallbackReplicas, now.In(location))
	if err := r.scaleTarget(ctx, &schedule, target.Replicas); err != nil {
		logger.Error(err, "scaling target", "replicas", target.Replicas)
		return r.finish(ctx, &schedule, err)
	}

	if schedule.Status.DesiredReplicas != target.Replicas || schedule.Status.ActiveWindow != target.Window {
		transition := metav1.NewTime(now)
		schedule.Status.LastTransitionTime = &transition
	}
	schedule.Status.DesiredReplicas = target.Replicas
	schedule.Status.ActiveWindow = target.Window
	return r.finish(ctx, &schedule, nil)
}

func (r *Reconciler) now() time.Time {
	if r.Clock != nil {
		return r.Clock()
	}
	return time.Now()
}

func (r *Reconciler) scaleTarget(ctx context.Context, schedule *platformv1alpha1.ScaleSchedule, replicas int32) error {
	ref := schedule.Spec.TargetRef
	groupVersion, err := schema.ParseGroupVersion(ref.APIVersion)
	if err != nil {
		return fmt.Errorf("target apiVersion: %w", err)
	}

	target := &unstructured.Unstructured{}
	target.SetGroupVersionKind(groupVersion.WithKind(ref.Kind))
	key := types.NamespacedName{Namespace: schedule.Namespace, Name: ref.Name}
	if err := r.Get(ctx, key, target); err != nil {
		return fmt.Errorf("get %s %s: %w", ref.Kind, key, err)
	}

	current, found, err := unstructured.NestedInt64(target.Object, "spec", "replicas")
	if err != nil {
		return fmt.Errorf("read spec.replicas of %s: %w", key, err)
	}
	if !found {
		return fmt.Errorf("%s %s has no spec.replicas", ref.Kind, key)
	}
	if current == int64(replicas) {
		return nil
	}

	if err := unstructured.SetNestedField(target.Object, int64(replicas), "spec", "replicas"); err != nil {
		return fmt.Errorf("set spec.replicas of %s: %w", key, err)
	}
	return r.Update(ctx, target)
}

// finish records status and picks the next evaluation time.
func (r *Reconciler) finish(ctx context.Context, schedule *platformv1alpha1.ScaleSchedule, cause error) (ctrl.Result, error) {
	now := r.now()
	schedule.Status.ObservedGeneration = schedule.Generation

	condition := metav1.Condition{
		Type:               ConditionScheduled,
		Status:             metav1.ConditionTrue,
		Reason:             "WindowsCompiled",
		Message:            "all windows resolve",
		ObservedGeneration: schedule.Generation,
		LastTransitionTime: metav1.NewTime(now),
	}
	if cause != nil {
		condition.Status = metav1.ConditionFalse
		condition.Reason = "InvalidSchedule"
		condition.Message = cause.Error()
	}
	apimeta.SetStatusCondition(&schedule.Status.Conditions, condition)

	if err := r.Status().Update(ctx, schedule); err != nil {
		if apierrors.IsConflict(err) {
			return ctrl.Result{Requeue: true}, nil
		}
		return ctrl.Result{}, err
	}

	windows, err := scaling.Compile(schedule.Spec.Windows)
	if err != nil || cause != nil {
		return ctrl.Result{RequeueAfter: time.Minute}, nil
	}
	location := time.UTC
	if zone := schedule.Spec.TimeZone; zone != "" {
		if loaded, loadErr := time.LoadLocation(zone); loadErr == nil {
			location = loaded
		}
	}
	return ctrl.Result{RequeueAfter: scaling.NextTransition(windows, now.In(location))}, nil
}

// SetupWithManager registers the controller.
func (r *Reconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.ScaleSchedule{}).
		Complete(r)
}
