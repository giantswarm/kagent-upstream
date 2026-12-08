package session

import (
	"context"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/stretchr/testify/require"
	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kagent-dev/kagent/go/core/internal/database"
)

func TestQuiescenceSuspendFailure(t *testing.T) {
	t.Run("Given a settled turn's claimed boundary, when its Suspend fails, assert that the failure is counted and the claim stays held", func(t *testing.T) {
		reader := metric.NewManualReader()
		provider := metric.NewMeterProvider(metric.WithReader(reader))
		previous := otel.GetMeterProvider()
		otel.SetMeterProvider(provider)
		t.Cleanup(func() {
			otel.SetMeterProvider(previous)
			require.NoError(t, provider.Shutdown(context.Background()))
		})
		store, session := lifecycleFixture(t)
		actors := &retryTestActors{lifecycleTestActors: &lifecycleTestActors{actors: map[string]*ateapipb.Actor{}}}
		workflow := NewActorWorkflow(store, actors, make(chan struct{}, 1), time.Hour)
		session, err := workflow.Create(t.Context(), session)
		require.NoError(t, err)
		request := stageQuiescenceTask(t, store.Client, session, a2a.TaskStateCompleted)
		require.NoError(t, store.SettleSessionTask(t.Context(), session.Id, request.TaskId, request.Version))
		work, err := store.ClaimSessionQuiescence(t.Context())
		require.NoError(t, err)
		actors.mutationErr = status.Error(codes.Unavailable, "worker restarted")

		workflow.quiesceIdleSession(t.Context(), work)

		require.EqualValues(t, 1, suspendFailures(t, reader))
		_, err = store.ClaimSessionQuiescence(t.Context())
		require.ErrorIs(t, err, database.ErrNotFound, "the failed holder keeps its claim until the lease runs out")
	})
}

func suspendFailures(t *testing.T, reader *metric.ManualReader) int64 {
	t.Helper()
	var metrics metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &metrics))
	for _, scope := range metrics.ScopeMetrics {
		for _, measurement := range scope.Metrics {
			if measurement.Name != "kagent.session.suspend_failed" {
				continue
			}
			sum := measurement.Data.(metricdata.Sum[int64])
			require.Len(t, sum.DataPoints, 1)
			reason, ok := sum.DataPoints[0].Attributes.Value(attribute.Key("reason"))
			require.True(t, ok)
			require.Equal(t, "SuspendFailed", reason.AsString())
			return sum.DataPoints[0].Value
		}
	}
	return 0
}
