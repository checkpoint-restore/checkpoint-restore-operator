package controller

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	v1 "github.com/checkpoint-restore/checkpoint-restore-operator/api/v1"
)

type stubCheckpointer struct{ err error }

func (s *stubCheckpointer) createCheckpoint(context.Context, string, string, string, string) (string, error) {
	return "", s.err
}

var _ = Describe("CheckpointSchedule status", func() {
	It("reports the result of every checkpoint, whichever trigger asked for it", func() {
		Expect(v1.AddToScheme(scheme.Scheme)).To(Succeed())
		schedule := &v1.CheckpointSchedule{
			ObjectMeta: metav1.ObjectMeta{Name: "s", Namespace: "default"},
		}
		c := fake.NewClientBuilder().WithScheme(scheme.Scheme).
			WithObjects(schedule).WithStatusSubresource(schedule).Build()
		stub := &stubCheckpointer{err: errors.New("criu not installed")}
		r := &CheckpointScheduleReconciler{Client: c, Checkpointer: stub}
		creator := r.statusRecorder(client.ObjectKeyFromObject(schedule))

		read := func() *v1.CheckpointSchedule {
			got := &v1.CheckpointSchedule{}
			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(schedule), got)).To(Succeed())
			return got
		}

		_, err := creator.createCheckpoint(context.Background(), "default", "pod-1", "app", "node-1")
		Expect(err).To(MatchError("criu not installed"))
		cond := meta.FindStatusCondition(read().Status.Conditions, conditionLastCheckpointSucceeded)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Status).To(Equal(metav1.ConditionFalse))
		Expect(cond.Message).To(Equal("default/pod-1/app: criu not installed"))
		Expect(read().Status.CheckpointsCreated).To(Equal(0))

		stub.err = nil
		_, err = creator.createCheckpoint(context.Background(), "default", "pod-1", "app", "node-1")
		Expect(err).NotTo(HaveOccurred())
		Expect(meta.IsStatusConditionTrue(read().Status.Conditions, conditionLastCheckpointSucceeded)).To(BeTrue())
		Expect(read().Status.CheckpointsCreated).To(Equal(1))
		// only the interval trigger moves this, it schedules the next run
		Expect(read().Status.LastCheckpointTime).To(BeNil())
	})
})
