package session

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/kagent-dev/kagent/go/core/internal/database"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
	"github.com/kagent-dev/kagent/go/pkg/logging"
)

var _ manager.Runnable = (*ActorWorkflow)(nil)
var _ manager.LeaderElectionRunnable = (*ActorWorkflow)(nil)

// Every API replica can process idle work; PostgreSQL grants each claim once.
func (*ActorWorkflow) NeedLeaderElection() bool { return false }

// wakeQuiescence is a bounded, nonblocking hint. A buffered signal survives a
// settlement racing with a worker's empty scan or a burst while all workers are
// busy. PostgreSQL, rather than the channel, holds the work to drain.
func (w *ActorWorkflow) wakeQuiescence() {
	select {
	case w.quiescenceWake <- struct{}{}:
	default:
	}
}

// Start suspends idle sessions to VOLUMES independently of task publication.
// Startup and periodic recovery scans discover work missed by local signals.
// Workers drain claims with bounded concurrency; task reads never wait for them.
func (w *ActorWorkflow) Start(ctx context.Context) error {
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			timer := time.NewTimer(w.recoveryInterval)
			defer timer.Stop()
			for ctx.Err() == nil {
				work, err := w.store.ClaimSessionQuiescence(ctx)
				if err == nil {
					// Hand off a hint before runtime I/O so a single settlement
					// burst can enlist all workers, even if this actor is slow.
					w.wakeQuiescence()
					w.quiesceIdleSession(ctx, work)
					continue
				}
				delay := min(time.Second, w.recoveryInterval)
				if errors.Is(err, database.ErrNotFound) {
					pending, pendingErr := w.store.HasPendingSessionQuiescence(ctx)
					if pendingErr != nil {
						err = pendingErr
					} else if !pending {
						delay = w.recoveryInterval
					}
				}
				if !errors.Is(err, database.ErrNotFound) && ctx.Err() == nil {
					logging.FromContext(ctx).ErrorContext(ctx, "claim runtime boundary", "error", err)
				}
				timer.Reset(delay)
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				case <-w.quiescenceWake:
				}
			}
		})
	}
	workers.Wait()
	return nil
}

func (w *ActorWorkflow) quiesceIdleSession(ctx context.Context, work *database.SessionQuiescence) {
	log := logging.FromContext(ctx).With("session_id", work.Session.Id, "version", work.Version, "executor_id", work.ExecutorID)
	if work.TakenOver {
		log.InfoContext(ctx, "taking over a runtime boundary whose holder's lease ran out")
	}
	// Every Suspend carries this holder's fencing token, newer than any an
	// earlier holder sent: Substrate refuses a late Suspend of a holder this
	// one replaced, and refuses this one once a later holder's token is
	// recorded.
	generation, err := w.store.NextQuiescenceFencingGeneration(ctx)
	if err != nil {
		log.ErrorContext(ctx, "take a fencing generation", "error", err)
		return
	}
	runtimeCtx, cancel := context.WithTimeout(substrate.WithFencingToken(ctx, work.ExecutorID.String(), generation), database.RuntimeOperationTimeout)
	snapshot, err := w.Quiesce(runtimeCtx, work.Session)
	cancel()
	if err != nil {
		// The Substrate request may still complete. The claim stays held until
		// its lease runs out; the next holder then quiesces again under a
		// newer token, which a late Suspend of this one cannot overtake.
		if st := status.Convert(err); st.Code() == codes.FailedPrecondition && strings.Contains(st.Message(), "fencing token") {
			log.InfoContext(ctx, "runtime boundary superseded by a newer fencing token", "error", err)
			return
		}
		log.ErrorContext(ctx, "runtime boundary outcome unknown", "task_id", work.TaskID, "reason", suspendFailedReason, "error", err)
		countSuspendFailure(ctx)
		return
	}
	// Keep a known snapshot until its reference is stored. Retry database failures
	// without repeating runtime work; give shutdown one bounded completion attempt.
	for delay := 100 * time.Millisecond; ; delay = min(2*delay, 5*time.Second) {
		finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err = w.store.FinishSessionQuiescence(finishCtx, work, snapshot)
		finishCancel()
		if err == nil {
			return
		}
		logging.FromContext(ctx).ErrorContext(ctx, "record idle runtime outcome", "session_id", work.Session.Id, "version", work.Version, "error", err)
		if errors.Is(err, database.ErrNotFound) || errors.Is(err, database.ErrConflict) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

const suspendFailedReason = "SuspendFailed"

// countSuspendFailure counts a quiescence Suspend that failed while its holder
// still owned the claim. The instrument is looked up per failure so it follows
// the meter provider installed when the failure happens.
func countSuspendFailure(ctx context.Context) {
	failed, err := otel.Meter("github.com/kagent-dev/kagent/go/core/internal/service/session").Int64Counter(
		"kagent.session.suspend_failed",
		metric.WithDescription("Suspends of a settled turn's runtime that failed; the boundary is suspended again once its claim's lease runs out."),
		metric.WithUnit("{suspend}"))
	if err != nil {
		logging.FromContext(ctx).ErrorContext(ctx, "create suspend failure counter", "error", err)
		return
	}
	failed.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", suspendFailedReason)))
}
