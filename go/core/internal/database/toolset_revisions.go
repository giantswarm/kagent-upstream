package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	"github.com/kagent-dev/kagent/go/core/internal/egress"
	"github.com/kagent-dev/kagent/go/core/pkg/egresspolicy"
)

// ToolsetRevisionGrace is how long runtime revision cleanup keeps an
// unreferenced toolset revision (one whose source snapshot carries "toolset")
// after it was last recorded. A toolset revision is bound to its ActorTemplate
// before any session references it, since its golden boot reads its bootstrap
// bundle through that binding; the grace exceeds a session's toolset
// preparation, and every preparation and repoint attempt records it again.
const ToolsetRevisionGrace = 30 * time.Minute

// GetLatestAgentRevision returns the revision new sessions of an active Agent
// start from, or ErrNotFound when the Agent has none ready.
func (c *Client) GetLatestAgentRevision(ctx context.Context, namespace, name string) (*RuntimeRevision, error) {
	row, err := queryOne(ctx, c.db, `
		SELECT r.revision, r.namespace, r.agent_name, r.agent_uid,
		    r.source_snapshot, r.egress_destinations, r.token_passthrough_targets, r.credentials, r.actor_template_atespace, r.actor_template_name, r.actor_template_uid,
		    r.actor_template_spec_digest, r.agent_card, r.deleted_at
		FROM agent_definition p
		JOIN agent_runtime_revision r ON r.revision = p.latest_successful_revision AND r.deleted_at IS NULL
		WHERE p.namespace = $1 AND p.agent_name = $2 AND p.retired_at IS NULL
	`, pgx.RowToStructByName[runtimeRevisionRow], namespace, name)
	if err != nil {
		return nil, fmt.Errorf("get latest prepared runtime revision: %w", notFoundOr(err))
	}
	return toRuntimeRevision(row)
}

// ReserveToolsetRevision records a toolset revision of an active Agent before
// its ActorTemplate exists, so runtime revision cleanup finds the template if
// no session ever references it. A new reservation carries no template UID
// (RecordRuntimeRevision binds it); an existing one keeps its binding, and
// each call refreshes it for ToolsetRevisionGrace. An Agent no longer active
// at the revision's identity returns ErrNotFound, a revision being deleted
// ErrObjectDeleting.
func (c *Client) ReserveToolsetRevision(ctx context.Context, toolset RuntimeRevision) error {
	if toolset.AgentCard == nil {
		return fmt.Errorf("runtime revision %s has no Agent Card", toolset.Revision)
	}
	card, err := proto.Marshal(toolset.AgentCard)
	if err != nil {
		return fmt.Errorf("encode runtime revision Agent Card: %w", err)
	}
	destinations, credentials, targets := toolset.EgressDestinations, toolset.Credentials, toolset.TokenPassthroughTargets
	if destinations == nil {
		destinations = []string{}
	}
	if credentials == nil {
		credentials = []egress.Credential{}
	}
	if targets == nil {
		targets = []egresspolicy.GatewayTarget{}
	}
	return c.withTx(ctx, func(tx pgx.Tx) error {
		// Match definition preparation and GC: source before revision.
		if _, err := queryOne(ctx, tx, `
			SELECT 1 FROM agent_definition
			WHERE namespace = $1 AND agent_name = $2 AND agent_uid = $3 AND retired_at IS NULL
			FOR UPDATE
		`, pgx.RowTo[int], toolset.Namespace, toolset.AgentName, toolset.AgentUID); err != nil {
			return fmt.Errorf("lock Agent of toolset revision %s: %w", toolset.Revision, notFoundOr(err))
		}
		result, err := tx.Exec(ctx, `
			INSERT INTO runtime_revision (revision, kind, namespace, source_snapshot, egress_destinations,
			    actor_template_atespace, actor_template_name, actor_template_spec_digest, credentials, token_passthrough_targets)
			VALUES ($1, 'agent', $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (revision) DO UPDATE SET updated_at = NOW()
			WHERE runtime_revision.deleted_at IS NULL AND runtime_revision.kind = 'agent'
		`, toolset.Revision, toolset.Namespace, toolset.SourceSnapshot, destinations,
			toolset.ActorTemplateAtespace, toolset.ActorTemplateName, toolset.ActorTemplateSpecDigest, credentials, targets)
		if err != nil {
			return fmt.Errorf("reserve toolset revision %s: %w", toolset.Revision, err)
		}
		if result.RowsAffected() == 0 {
			return lockRuntimeRevisionForReference(ctx, tx, toolset.Revision, runtimeKindAgent)
		}
		return execSQL(ctx, tx, `
			INSERT INTO agent_revision (revision, agent_name, agent_uid, agent_card)
			VALUES ($1, $2, $3, $4) ON CONFLICT (revision) DO NOTHING
		`, toolset.Revision, toolset.AgentName, toolset.AgentUID, card)
	})
}

// CreateToolsetSession is CreateSession for a session pinned to revision, a
// toolset revision the caller prepared from the requested Agent's latest
// successful revision, instead of that revision itself. An Agent no longer
// active at the revision's identity returns ErrNotFound.
func (c *Client) CreateToolsetSession(ctx context.Context, request *apiv1.Session, requestID, revision string) (*apiv1.Session, bool, error) {
	return c.createSession(ctx, request, requestID, func(ctx context.Context, tx pgx.Tx) (sessionRow, error) {
		// The Agent is locked before the revision, the order insertSession uses.
		if _, err := queryOne(ctx, tx, `
			SELECT 1 FROM agent_definition p
			WHERE p.namespace = $1 AND p.agent_name = $2 AND p.retired_at IS NULL
			  AND p.agent_uid = (SELECT a.agent_uid FROM agent_revision a WHERE a.revision = $3)
			FOR UPDATE OF p
		`, pgx.RowTo[int], request.GetAgent().GetRef().GetNamespace(), request.GetAgent().GetRef().GetName(), revision); err != nil {
			return sessionRow{}, fmt.Errorf("lock Agent of toolset revision %s: %w", revision, notFoundOr(err))
		}
		return insertPinnedSession(ctx, tx, request, requestID, revision)
	})
}
