package controller

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"istio.io/istio/pkg/kube/krt"
	"istio.io/istio/pkg/kube/krt/krttest"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	kagentfake "github.com/kagent-dev/kagent/go/api/clientset/versioned/fake"
	kagentv1alpha3 "github.com/kagent-dev/kagent/go/api/v1alpha3"
)

func TestReconcilerStatusWriteAfterConcurrentModelConfigUpdate(t *testing.T) {
	cached := &kagentv1alpha3.ModelConfig{
		ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "sonnet", Generation: 1, ResourceVersion: "1"},
	}
	live := cached.DeepCopy()
	live.ResourceVersion = "2"
	live.Annotations = map[string]string{"example.com/touched": "true"}
	desired := kagentv1alpha3.ModelConfigStatus{
		ObservedGeneration: 1,
		SecretHash:         "hash",
		Conditions: []metav1.Condition{{
			Type: kagentv1alpha3.ModelConfigConditionTypeResolvedRefs, Status: metav1.ConditionTrue, Reason: "Resolved", ObservedGeneration: 1,
		}},
	}

	mock := krttest.NewMock(t, []any{
		cached,
		krt.ObjectWithStatus[*kagentv1alpha3.ModelConfig, kagentv1alpha3.ModelConfigStatus]{Obj: cached, Status: desired},
	})
	collections := Collections{
		ModelConfigs:        krttest.GetMockCollection[*kagentv1alpha3.ModelConfig](mock),
		ModelConfigStatuses: krttest.GetMockCollection[krt.ObjectWithStatus[*kagentv1alpha3.ModelConfig, kagentv1alpha3.ModelConfigStatus]](mock),
	}
	clientset := kagentfake.NewSimpleClientset(live)
	conflictOnStaleUpdate(clientset)
	statusClient := clientset.ApiV1alpha3()
	reconciler := &Reconciler{collections: collections, status: statusClient}

	require.NoError(t, reconciler.reconcileModelConfigStatus(t.Context(), "team-a/sonnet"))

	updated, err := statusClient.ModelConfigs("team-a").Get(t.Context(), "sonnet", metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, "hash", updated.Status.SecretHash)
	require.Equal(t, int64(1), updated.Status.ObservedGeneration)
	require.True(t, apimeta.IsStatusConditionTrue(updated.Status.Conditions, kagentv1alpha3.ModelConfigConditionTypeResolvedRefs))
	require.Equal(t, live.Annotations, updated.Annotations)
}

// conflictOnStaleUpdate makes the fake reject an update whose resourceVersion
// is not the stored one, as the API server does.
func conflictOnStaleUpdate(clientset *kagentfake.Clientset) {
	clientset.PrependReactor("update", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		update := action.(k8stesting.UpdateAction)
		object := update.GetObject().(metav1.Object)
		stored, err := clientset.Tracker().Get(update.GetResource(), update.GetNamespace(), object.GetName())
		if err != nil {
			return false, nil, nil
		}
		if stored.(metav1.Object).GetResourceVersion() != object.GetResourceVersion() {
			return true, nil, apierrors.NewConflict(update.GetResource().GroupResource(), object.GetName(), errors.New("the object has been modified"))
		}
		return false, nil, nil
	})
}
