package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	"github.com/kagent-dev/kagent/go/core/internal/database"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
	"github.com/kagent-dev/kagent/go/pkg/logging"
)

type workflowStore interface {
	GetSessionGeneration(context.Context, string) (*database.SessionGeneration, error)
	BeginCrashedSessionRecovery(context.Context, *database.SessionGeneration, database.SessionTaskSnapshot) (*database.SessionOperation, error)
	RecordLostSessionRuntime(context.Context, string, uuid.UUID, string) (*apiv1.Session, error)
	ClaimSessionQuiescence(context.Context) (*database.SessionQuiescence, error)
	HasPendingSessionQuiescence(context.Context) (bool, error)
	FinishSessionQuiescence(context.Context, *database.SessionQuiescence, *database.SessionTaskSnapshot) error
	NextQuiescenceFencingGeneration(context.Context) (int64, error)
	RecordSessionQuiescenceFailure(context.Context, *database.SessionQuiescence, string, string) error
	GetSessionForRuntime(context.Context, string, string) (*apiv1.Session, error)
	GetSessionCheckpointSnapshot(context.Context, string, string) (*database.SessionTaskSnapshot, string, error)
	GetRuntimeRevision(context.Context, string) (*database.RuntimeRevision, error)
	GetConversionTarget(context.Context, string) (*database.RuntimeRevision, error)
	RepointSession(context.Context, string, string, string) (*apiv1.Session, error)
	BeginSessionOperation(context.Context, string, apiv1.RuntimeOperation, bool) (*database.SessionOperation, error)
	ClaimSessionOperation(context.Context, string, uuid.UUID, uuid.UUID) (bool, error)
	ReleaseRuntimeOperation(context.Context, string, uuid.UUID, uuid.UUID) error
	FinishSessionOperation(context.Context, string, uuid.UUID, uuid.UUID, string, string, string) (*apiv1.Session, error)
	GetSessionOperation(context.Context, string, uuid.UUID) (*database.SessionOperation, error)
}

type actorClient interface {
	substrate.LifecycleClient
	RepointActor(context.Context, string, string, string, string) (*ateapipb.Actor, error)
}

// ActorWorkflow runs the imperative Substrate operations behind Session
// lifecycle RPCs. Only the claiming caller issues lifecycle mutations; others
// observe current completion or receive a pending/superseded-operation error.
type ActorWorkflow struct {
	store            workflowStore
	actors           actorClient
	recoveryInterval time.Duration
	quiescenceWake   chan struct{}
	directories      DirectoryReleaser
	// toolImages prepares the toolset revision a session with tool images
	// moves to (WithSessionToolImages).
	toolImages *ToolImages
}

// quiescenceWake is a shared, single-slot hint channel. Callers must not close it;
// the workflow stops through context cancellation.
func NewActorWorkflow(store workflowStore, actors actorClient, quiescenceWake chan struct{}, recoveryInterval time.Duration, options ...WorkflowOption) *ActorWorkflow {
	w := &ActorWorkflow{store: store, actors: actors, recoveryInterval: recoveryInterval, quiescenceWake: quiescenceWake}
	for _, option := range options {
		option(w)
	}
	return w
}

// Quiesce durably suspends the runtime without changing the Session's
// logical READY state and records its external snapshot URI. Only a checkpoint
// retains a copy after the Actor advances.
func (w *ActorWorkflow) Quiesce(ctx context.Context, session *apiv1.Session) (*database.SessionTaskSnapshot, error) {
	revision, err := w.store.GetRuntimeRevision(ctx, session.GetPreparedRevision())
	if err != nil {
		return nil, fmt.Errorf("load prepared revision: %w", err)
	}
	atespace, name := revision.ActorTemplateAtespace, substrate.ActorName(session.GetId())
	current, err := w.actors.GetActor(ctx, atespace, name)
	if err != nil {
		return nil, err
	}
	if err := w.verifyActor(ctx, session, revision, current); err != nil {
		return nil, err
	}
	actor, err := w.actors.SuspendActor(ctx, atespace, name)
	if err != nil {
		return nil, fmt.Errorf("suspend Actor %s/%s: %w", atespace, name, err)
	}
	if actor.GetStatus().GetState() != ateapipb.ActorState_ACTOR_STATE_SUSPENDED {
		return nil, fmt.Errorf("suspend Actor %s/%s returned status %s", atespace, name, actor.GetStatus().GetState())
	}
	metadata := actor.GetMetadata()
	if !validActorIdentity(actor, revision, name) || metadata.GetUid() != current.GetMetadata().GetUid() {
		return nil, fmt.Errorf("suspend actor %s/%s returned invalid identity", atespace, name)
	}
	snapshot := substrate.LatestActorSnapshot(actor)
	if substrate.SnapshotURI(snapshot) == "" {
		return nil, fmt.Errorf("suspend Actor %s/%s returned no snapshot", atespace, name)
	}
	fidelity := snapshot.GetFidelity()
	if fidelity != ateapipb.SnapshotFidelity_SNAPSHOT_FIDELITY_VOLUMES {
		return nil, fmt.Errorf("actor %s/%s returned invalid snapshot fidelity %s", atespace, name, fidelity)
	}
	return &database.SessionTaskSnapshot{
		Atespace: atespace, URI: substrate.SnapshotURI(snapshot),
		Fidelity: fidelity.String(),
	}, nil
}

// Create provisions the persisted session once, using its pinned checkpoint for
// forks. Retries return current state; an uncertain prior creation blocks execution.
func (w *ActorWorkflow) Create(ctx context.Context, session *apiv1.Session) (*apiv1.Session, error) {
	return w.run(ctx, session.GetId(), apiv1.RuntimeOperation_RUNTIME_OPERATION_CREATE, false)
}

// Suspend is used by controller-owned deadline cleanup when no scheduled task
// can be identified.
// It returns after the Actor and Session are suspended; retries observe the same
// operation rather than issuing a second mutation. It has no public Session RPC.
func (w *ActorWorkflow) Suspend(ctx context.Context, session *apiv1.Session) (*apiv1.Session, error) {
	return w.run(ctx, session.GetId(), apiv1.RuntimeOperation_RUNTIME_OPERATION_SUSPEND, false)
}

// Delete closes admission before stopping and deleting compute. It can supersede
// unissued work and any crash recovery, but never deletes a session while another
// issued call is uncertain.
func (w *ActorWorkflow) Delete(ctx context.Context, session *apiv1.Session, force bool) (*apiv1.Session, error) {
	return w.run(ctx, session.GetId(), apiv1.RuntimeOperation_RUNTIME_OPERATION_DELETE, force)
}

func (w *ActorWorkflow) run(ctx context.Context, sessionID string, requestedKind apiv1.RuntimeOperation, force bool) (*apiv1.Session, error) {
	ctx, cancelAttempt := context.WithTimeout(ctx, database.RuntimeOperationTimeout)
	defer cancelAttempt()
	operation, err := w.store.BeginSessionOperation(ctx, sessionID, requestedKind, force)
	if err != nil {
		return nil, err
	}
	return w.execute(ctx, operation)
}

// execute keeps lifecycle preparation separate from the durable issue boundary.
// Multiple callers may prepare using read-only calls; exactly one can authorize
// runtime mutations for a bounded attempt. Errors retain the operation and its
// resource pins so a client retry can continue it. Session admission still
// serializes lifecycle against runtime writes, idle work, and checkpoints.
func (w *ActorWorkflow) execute(ctx context.Context, operation *database.SessionOperation) (_ *apiv1.Session, err error) {
	sessionID := operation.Instance.Id
	if operation.Instance.Operation == apiv1.RuntimeOperation_RUNTIME_OPERATION_NONE {
		return operationOutcome(operation)
	}
	kind := operation.Instance.Operation
	session := operation.Instance
	revision, err := w.store.GetRuntimeRevision(ctx, session.GetPreparedRevision())
	if err != nil {
		return w.failPreparation(ctx, operation, fmt.Errorf("load prepared revision: %w", err))
	}
	var snapshot *database.SessionTaskSnapshot
	var tagName string
	if kind == apiv1.RuntimeOperation_RUNTIME_OPERATION_CREATE && operation.SourceCheckpointID != nil {
		snapshot, _, err = w.store.GetSessionCheckpointSnapshot(ctx, operation.SourceCheckpointID.String(), session.Creator)
		if err != nil {
			return w.failPreparation(ctx, operation, fmt.Errorf("load pinned checkpoint: %w", err))
		}
		if snapshot == nil || snapshot.URI == "" || snapshot.Atespace == "" || snapshot.Fidelity != "SNAPSHOT_FIDELITY_VOLUMES" {
			return w.failPreparation(ctx, operation, fmt.Errorf("fork requires a retained volume checkpoint"))
		}
		tagName = "checkpoint-" + operation.SourceCheckpointID.String()
	}

	binding := substrate.ActorBinding{Revision: revision.Revision, Atespace: revision.ActorTemplateAtespace, Name: substrate.ActorName(session.Id),
		TemplateAtespace: revision.ActorTemplateAtespace, TemplateName: revision.ActorTemplateName}
	var creation *substrate.ActorCreation
	if kind == apiv1.RuntimeOperation_RUNTIME_OPERATION_CREATE {
		creation = &substrate.ActorCreation{}
		creation.ExistingVolumes, err = substrate.SessionExistingVolumes(session.Id, session.GetVolumeSource())
		if err != nil {
			return w.failPreparation(ctx, operation, fmt.Errorf("session volume source: %w", err))
		}
		if snapshot != nil && len(creation.ExistingVolumes) != 0 {
			return w.failPreparation(ctx, operation, fmt.Errorf("a fork cannot start on a volume source: Substrate creates no Actor with existing volumes from a tag"))
		}
		if snapshot != nil {
			creation.Snapshot = &substrate.ActorSnapshot{Tag: &ateapipb.ObjectRef{Atespace: snapshot.Atespace, Name: tagName}, URI: snapshot.URI, Fidelity: ateapipb.SnapshotFidelity_SNAPSHOT_FIDELITY_VOLUMES}
		}
	}
	var transition *substrate.ActorTransition
	switch {
	case database.CrashRecoveryAdmitted(session):
		transition, err = substrate.PrepareActorRevert(ctx, w.actors, binding)
	case operation.ExecutorID != uuid.Nil:
		transition, err = substrate.PrepareActorRetry(ctx, w.actors, binding, kind, creation)
	default:
		transition, err = substrate.PrepareActorTransition(ctx, w.actors, binding, kind, creation)
	}
	if err != nil {
		return w.failPreparation(ctx, operation, err)
	}

	if uid := transition.ActorUID(); uid != "" && kind != apiv1.RuntimeOperation_RUNTIME_OPERATION_CREATE {
		if _, err := w.store.GetSessionForRuntime(ctx, session.Id, uid); err != nil {
			if database.CrashRecoveryAdmitted(session) && errors.Is(err, database.ErrNotFound) {
				err = fmt.Errorf("runtime Actor was replaced: %w", substrate.ErrActorUnrecoverable)
			}
			return w.failPreparation(ctx, operation, fmt.Errorf("verify runtime actor UID: %w", err))
		}
	}

	executorID := uuid.New()
	claimed, err := w.store.ClaimSessionOperation(ctx, sessionID, operation.ID, executorID)
	if err != nil {
		return nil, err
	}
	if !claimed {
		// A superseded generation returns a conflict without runtime work.
		current, err := w.store.GetSessionOperation(ctx, sessionID, operation.ID)
		if err != nil {
			return nil, err
		}
		return operationOutcome(current)
	}
	defer func() {
		if err == nil {
			return // Completion already cleared the claim.
		}
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		err = errors.Join(err, w.store.ReleaseRuntimeOperation(finishCtx, sessionID, operation.ID, executorID))
	}()
	if err := substrate.ApplyActorTransition(ctx, w.actors, transition); err != nil {
		return nil, fmt.Errorf("lifecycle operation %s remains pending: %w", operation.ID, err)
	}
	var authority string
	if kind == apiv1.RuntimeOperation_RUNTIME_OPERATION_CREATE {
		authority = substrate.ActorHost(binding.Atespace, binding.Name, "")
	}

	// A disconnected client must not discard an already known runtime outcome.
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	finished, err := w.store.FinishSessionOperation(finishCtx, sessionID, operation.ID, executorID, authority, transition.ActorUID(), "")
	if err == nil && kind == apiv1.RuntimeOperation_RUNTIME_OPERATION_DELETE && w.directories != nil && operation.Instance.GetVolumeSource() != nil {
		// Substrate never deletes the volume or the session's directory on it;
		// the volume's owner does, once told. A lost Event leaves the directory
		// to the owner's sweep by Session.last_turn_time.
		if releaseErr := w.directories.ReleaseSessionDirectory(finishCtx, operation.Instance); releaseErr != nil {
			logging.FromContext(ctx).ErrorContext(ctx, "release a deleted session's directory", "session_id", sessionID, "error", releaseErr)
		}
	}
	return finished, err
}

// failPreparation releases only unissued work. If another caller won, observe
// the same generation instead. Completion returns current state; supersession
// returns a conflict. A local preparation error cannot clear a newer operation.
func (w *ActorWorkflow) failPreparation(ctx context.Context, admitted *database.SessionOperation, cause error) (*apiv1.Session, error) {
	if database.CrashRecoveryAdmitted(admitted.Instance) {
		// Admission already failed the interrupted turn, so clearing the operation
		// would leave a FAILED Session that a retried RevertSession could not
		// continue. Delete can supersede the kept intent, even after a claim. A lost
		// Actor ends the recovery, so it is recorded instead.
		if errors.Is(cause, substrate.ErrActorUnrecoverable) {
			return nil, fmt.Errorf("%w: %w", cause, w.recordLost(ctx, admitted.Instance.Id, admitted.ID, "its Actor is missing or was replaced"))
		}
		return nil, cause
	}
	if admitted.ExecutorID != uuid.Nil {
		return nil, cause // An earlier attempt may have issued work; retain its intent.
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err := w.store.FinishSessionOperation(finishCtx, admitted.Instance.Id, admitted.ID, uuid.Nil, "", "", "lifecycle preparation failed")
	if errors.Is(err, database.ErrConflict) {
		operation, readErr := w.store.GetSessionOperation(finishCtx, admitted.Instance.Id, admitted.ID)
		if readErr != nil {
			return nil, errors.Join(cause, err, readErr)
		}
		return operationOutcome(operation)
	}
	return nil, errors.Join(cause, err)
}

func operationOutcome(operation *database.SessionOperation) (*apiv1.Session, error) {
	if operation.Instance.Operation == apiv1.RuntimeOperation_RUNTIME_OPERATION_NONE {
		return operation.Instance, nil
	}
	return nil, fmt.Errorf("lifecycle operation %s is pending; runtime effects may be unresolved: %w", operation.ID, database.ErrConflict)
}

// Verify the recorded actor UID before issuing lifecycle work. Names and
// templates alone also match an externally replaced actor, which we must not
// adopt or checkpoint as this session's runtime.
func (w *ActorWorkflow) verifyActor(ctx context.Context, session *apiv1.Session, revision *database.RuntimeRevision, actor *ateapipb.Actor) error {
	if !validActorIdentity(actor, revision, substrate.ActorName(session.Id)) {
		return fmt.Errorf("runtime actor identity or template changed")
	}
	if _, err := w.store.GetSessionForRuntime(ctx, session.Id, actor.GetMetadata().GetUid()); err != nil {
		return fmt.Errorf("verify runtime actor UID: %w", err)
	}
	return nil
}

func validActorIdentity(actor *ateapipb.Actor, revision *database.RuntimeRevision, name string) bool {
	metadata, ref := actor.GetMetadata(), actor.GetActorTemplate()
	return metadata.GetName() == name && metadata.GetAtespace() == revision.ActorTemplateAtespace && metadata.GetUid() != "" &&
		ref.GetAtespace() == revision.ActorTemplateAtespace && ref.GetName() == revision.ActorTemplateName
}

// repointTarget returns the revision an Actor of revision moves to, or nil
// when it stays. Only a revision converted from the line's 1.x schema moves:
// its runtime image speaks a runtime API this release no longer serves, so its
// session could not answer. The target is the agent's current revision of this
// release in the same atespace (GetConversionTarget); an Actor never moves
// between atespaces, and a session this release prepared keeps its revision.
func (w *ActorWorkflow) repointTarget(ctx context.Context, revision *database.RuntimeRevision) (*database.RuntimeRevision, error) {
	current, err := w.store.GetConversionTarget(ctx, revision.Revision)
	switch {
	case errors.Is(err, database.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("load current revision: %w", err)
	case current.Revision == revision.Revision || current.ActorTemplateAtespace != revision.ActorTemplateAtespace:
		return nil, nil
	}
	return current, nil
}

// repointActor moves a suspended Actor onto the ActorTemplate of target and
// gives it that revision's egress policy; an Actor already on the template
// keeps it. Substrate refuses, without effect, an Actor that is no longer
// suspended and a template whose volumes or snapshot location differ, since
// the Actor's data could not be restored onto it: that returns a nil Actor and
// the Actor stays where it is.
func (w *ActorWorkflow) repointActor(ctx context.Context, sessionID string, target *database.RuntimeRevision) (*ateapipb.Actor, error) {
	atespace, name := target.ActorTemplateAtespace, substrate.ActorName(sessionID)
	actor, err := w.actors.RepointActor(ctx, atespace, name, target.ActorTemplateAtespace, target.ActorTemplateName)
	if status.Code(err) == codes.FailedPrecondition {
		logging.FromContext(ctx).InfoContext(ctx, "the session stays on its prepared revision: Substrate refused the ActorTemplate of the revision it was moving to",
			"session_id", sessionID, "revision", target.Revision, "reason", status.Convert(err).Message())
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("repoint Actor %s/%s to ActorTemplate %s: %w", atespace, name, target.ActorTemplateName, err)
	}
	if !validActorIdentity(actor, target, name) || actor.GetStatus().GetState() != ateapipb.ActorState_ACTOR_STATE_SUSPENDED {
		return nil, fmt.Errorf("repoint Actor %s/%s returned unexpected identity or state", atespace, name)
	}
	if err := w.actors.EnsureActorEgressPolicy(ctx, atespace, name, target.Revision); err != nil {
		return nil, fmt.Errorf("apply Actor %s/%s egress policy of revision %s: %w", atespace, name, target.Revision, err)
	}
	return actor, nil
}

// RepointQuiesced moves the quiesced Actor of a READY session converted from
// the line's 1.x schema onto its agent's current revision, before a turn wakes
// it or because nothing has since the upgrade, and returns the session as it
// then is. The caller keeps every turn of its own off the session meanwhile:
// the gateway holds the turn's dispatch, the sweep visits only settled
// sessions. A session this release prepared, or whose Actor is live, not its
// own, or refused by Substrate, is returned unchanged. Two callers may move
// the same Actor, the gateway before a turn and the sweep of converted
// sessions: the second finds the Actor moved and records what the first has
// yet to. A lifecycle operation that claimed the session meanwhile wins: the
// Actor goes back to the template of the revision the session records.
func (w *ActorWorkflow) RepointQuiesced(ctx context.Context, session *apiv1.Session) (*apiv1.Session, error) {
	if session.GetState() != apiv1.RuntimeState_RUNTIME_STATE_READY || session.GetOperation() != apiv1.RuntimeOperation_RUNTIME_OPERATION_NONE {
		return session, nil
	}
	revision, err := w.store.GetRuntimeRevision(ctx, session.GetPreparedRevision())
	if err != nil {
		return nil, fmt.Errorf("load prepared revision: %w", err)
	}
	current, err := w.repointTarget(ctx, revision)
	if err != nil || current == nil {
		return session, err
	}
	if len(session.GetToolImages()) > 0 {
		// Substrate refuses an Actor's move onto a template with other
		// volumes: a converted session with tool images moves onto the
		// toolset revision of current for its own tool images.
		if current = w.toolsetRepointTarget(ctx, session, revision, current); current == nil {
			return session, nil
		}
	}
	atespace, name := revision.ActorTemplateAtespace, substrate.ActorName(session.GetId())
	actor, err := w.actors.GetActor(ctx, atespace, name)
	if err != nil {
		return nil, fmt.Errorf("get Actor %s/%s: %w", atespace, name, err)
	}
	if actor.GetStatus().GetState() != ateapipb.ActorState_ACTOR_STATE_SUSPENDED || (!validActorIdentity(actor, revision, name) && !validActorIdentity(actor, current, name)) {
		return session, nil
	}
	if _, err := w.store.GetSessionForRuntime(ctx, session.GetId(), actor.GetMetadata().GetUid()); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return session, nil
		}
		return nil, fmt.Errorf("verify runtime actor UID: %w", err)
	}
	repointed, err := w.repointActor(ctx, session.GetId(), current)
	if err != nil || repointed == nil {
		return session, err
	}
	updated, err := w.store.RepointSession(ctx, session.GetId(), revision.Revision, current.Revision)
	if errors.Is(err, database.ErrConflict) && updated.GetPreparedRevision() == revision.Revision {
		_, backErr := w.repointActor(ctx, session.GetId(), revision)
		return nil, errors.Join(err, backErr)
	}
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// toolsetRepointTarget returns the revision a session with tool images moves
// to from revision: current prepared with the session's tool images. Its
// ActorTemplate is created by the first caller and taken once its golden
// snapshot is ready; until then, for a session already on it, and when the
// toolset cannot be prepared or is no longer admitted, it returns nil and the
// session stays.
func (w *ActorWorkflow) toolsetRepointTarget(ctx context.Context, session *apiv1.Session, revision, current *database.RuntimeRevision) *database.RuntimeRevision {
	if w.toolImages == nil {
		return nil
	}
	log := logging.FromContext(ctx).With("session_id", session.GetId(), "revision", current.Revision)
	toolset, err := w.toolImages.sessionToolset(session.GetToolImages())
	if err != nil {
		log.WarnContext(ctx, "the session stays on its prepared revision: the controller no longer admits its tool images", "error", err)
		return nil
	}
	if id, err := substrate.ToolsetRevisionID(current.Revision, toolset); err == nil && id.String() == revision.Revision {
		return nil
	}
	target, ready, err := w.toolImages.prepare(ctx, current, toolset, false)
	if err != nil {
		log.WarnContext(ctx, "the session stays on its prepared revision: its toolset revision could not be prepared", "error", err)
		return nil
	}
	if !ready {
		log.InfoContext(ctx, "the session stays on its prepared revision until its toolset revision is prepared", "toolset_revision", target.Revision)
		return nil
	}
	return target
}
