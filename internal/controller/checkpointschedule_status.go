package controller

import (
	"context"

	v1 "github.com/checkpoint-restore/checkpoint-restore-operator/api/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// conditionLastCheckpointSucceeded says how the most recent checkpoint
// requested by a CheckpointSchedule ended.
const conditionLastCheckpointSucceeded = "LastCheckpointSucceeded"

// recordingCheckpointer writes the result of each checkpoint to the status of
// the schedule that asked for it. All triggers create checkpoints through it.
type recordingCheckpointer struct {
	next       Checkpointer
	reconciler *CheckpointScheduleReconciler
	schedule   types.NamespacedName
}

func (r *CheckpointScheduleReconciler) statusRecorder(schedule types.NamespacedName) Checkpointer {
	return &recordingCheckpointer{next: r.checkpointer(), reconciler: r, schedule: schedule}
}

func (rc *recordingCheckpointer) createCheckpoint(
	ctx context.Context,
	ns, podName, containerName, nodeName string,
) (string, error) {
	path, err := rc.next.createCheckpoint(ctx, ns, podName, containerName, nodeName)
	rc.reconciler.recordResult(ctx, rc.schedule, ns+"/"+podName+"/"+containerName, err)
	return path, err
}

func (r *CheckpointScheduleReconciler) recordResult(
	ctx context.Context,
	key types.NamespacedName,
	target string,
	checkpointErr error,
) {
	// Checkpoints of one schedule run in parallel, do not let them
	// conflict with each other.
	r.statusMu.Lock()
	defer r.statusMu.Unlock()

	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &v1.CheckpointSchedule{}
		if err := r.Get(ctx, key, latest); err != nil {
			return err
		}
		condition := metav1.Condition{
			Type:               conditionLastCheckpointSucceeded,
			Status:             metav1.ConditionTrue,
			Reason:             "CheckpointCreated",
			Message:            target,
			ObservedGeneration: latest.Generation,
		}
		if checkpointErr != nil {
			condition.Status = metav1.ConditionFalse
			condition.Reason = "CheckpointFailed"
			condition.Message = target + ": " + checkpointErr.Error()
		} else {
			latest.Status.CheckpointsCreated++
		}
		meta.SetStatusCondition(&latest.Status.Conditions, condition)
		return r.Status().Update(ctx, latest)
	}); err != nil {
		log.FromContext(ctx).Error(err, "failed to record checkpoint result", "schedule", key)
	}
}
