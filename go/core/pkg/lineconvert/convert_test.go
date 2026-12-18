package lineconvert

import (
	"context"
	"embed"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	testcontainers "github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	"github.com/kagent-dev/kagent/go/core/internal/egress"
	"github.com/kagent-dev/kagent/go/core/pkg/migrations"
	"github.com/kagent-dev/kagent/go/core/pkg/postgres"
)

// testdata/line-1 is the schema the line's 1.x controllers migrate: upstream's
// core 000001 at 92dd6caa, the line's core 2 to 7 and its giantswarm track 1
// and 2.
//
//go:embed testdata/line-1
var lineOneFS embed.FS

const (
	schema       = "kagent"
	vectorSchema = "public"
)

func startDB(t *testing.T) *pgxpool.Config {
	t.Helper()
	if testing.Short() {
		t.Skip("skip the PostgreSQL test in short mode")
	}
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "pgvector/pgvector:pg18-trixie",
		tcpostgres.WithDatabase("kagent_test"), tcpostgres.WithUsername("postgres"), tcpostgres.WithPassword("kagent"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(60*time.Second)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(ctx) })
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	config, err := postgres.PoolConfig(dsn, "postgres")
	require.NoError(t, err)
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer pool.Close()
	_, err = pool.Exec(ctx, "CREATE EXTENSION vector WITH SCHEMA public")
	require.NoError(t, err)
	return config
}

func lineOneSources() []migrations.Source {
	return []migrations.Source{
		{Name: "core", Schema: schema, VectorSchema: vectorSchema, TrackingTable: "schema_migrations", FS: lineOneFS, Dir: "testdata/line-1/core"},
		{Name: "vector", Schema: schema, VectorSchema: vectorSchema, TrackingTable: "vector_schema_migrations", FS: migrations.FS, Dir: "vector"},
		{Name: "giantswarm", Schema: schema, TrackingTable: "giantswarm_schema_migrations", FS: lineOneFS, Dir: "testdata/line-1/giantswarm"},
	}
}

func v1Sources(target string) []migrations.Source {
	return append(migrations.BuiltinSourcesInSchema(true, target, vectorSchema), migrations.LineSources(target)...)
}

func str(b []byte, num protowire.Number, v string) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendString(b, v)
}

func msg(b []byte, num protowire.Number, v []byte) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendBytes(b, v)
}

func timestamp(t *testing.T, seconds int64) []byte {
	t.Helper()
	b, err := proto.Marshal(&timestamppb.Timestamp{Seconds: seconds})
	require.NoError(t, err)
	return b
}

const toolImageOCI = "example.com/tools@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func lineSession(t *testing.T, id string) []byte {
	b := str(nil, 1, id)
	b = str(b, 2, "alice")
	b = msg(b, 15, str(str(nil, 1, "team-a"), 2, "my-agent"))
	b = str(b, 13, "a conversation")
	b = msg(b, 16, str(str(nil, 1, "task-1"), 2, "SuspendFailed"))
	b = msg(b, 17, msg(nil, 1, str(nil, 1, "nfs.csi.k8s.io")))
	b = str(b, 19, "owner/repository")
	b = str(b, 19, "owner/another")
	b = msg(b, 20, timestamp(t, 1700000010))
	b = msg(b, 21, str(str(nil, 1, "tools"), 2, toolImageOCI))
	b = msg(b, 10, timestamp(t, 1700000000))
	return b
}

func lineShare(t *testing.T, id, session string, permission uint64, created, expires int64) []byte {
	b := str(nil, 1, id)
	b = str(b, 2, session)
	b = protowire.AppendTag(b, 3, protowire.VarintType)
	b = protowire.AppendVarint(b, permission)
	b = msg(b, 4, timestamp(t, created))
	if expires > 0 {
		b = msg(b, 5, timestamp(t, expires))
	}
	return b
}

type ids struct {
	session, deleted, history, deletedHistory, shareWrite, shareRead, open, closed, checkpoint uuid.UUID
	suspended, suspendedHistory                                                                uuid.UUID
}

func seed(t *testing.T, ctx context.Context, conn *pgxpool.Conn) ids {
	t.Helper()
	id := ids{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := conn.Exec(ctx, query, args...)
		require.NoError(t, err, query)
	}
	exec(`INSERT INTO runtime_revision (revision, kind, namespace, source_snapshot, actor_template_atespace, actor_template_name, caller_credential,
			egress_destinations, credentials)
		VALUES ('rev1', 'agent', 'team-a', '{}', 'team-a', 'tmpl1', '{"hosts":["a"]}',
			'{https://api.example.com,https://api.example.com:8443,https://other.example.com}',
			'[{"hostname":"API.example.com","header":"Authorization","uri":"ate-secret://k8s.io/default/team-a/api/token"},'
			'{"hostname":"unlisted.example.com","header":"X-Key","uri":"ate-secret://k8s.io/default/team-a/key/value"},'
			'{"origin":"https://other.example.com","header":"X-Other","uri":"ate-secret://k8s.io/default/team-a/other/value"},'
			'{"hostname":"chatgpt.com","header":"Authorization","prefix":"Bearer ","pathPrefix":"/backend-api/codex/","fromSession":true}]')`)
	exec(`INSERT INTO agent_revision (revision, agent_name, agent_uid, agent_card) VALUES ('rev1', 'my-agent', 'uid-1', '\x00')`)
	exec(`INSERT INTO agent_definition (namespace, agent_name, agent_uid, desired_revision) VALUES ('team-a', 'my-agent', 'uid-1', 'rev1')`)
	for _, s := range []struct {
		session, history uuid.UUID
		state, revision  any
		reason           any
	}{
		{id.session, id.history, "RUNTIME_STATE_READY", "rev1", nil},
		{id.deleted, id.deletedHistory, "RUNTIME_STATE_DELETED", nil, "agent_deleted"},
		{id.suspended, id.suspendedHistory, "RUNTIME_STATE_SUSPENDED", "rev1", nil},
	} {
		exec(`INSERT INTO a2a_context (id, context_id) VALUES ($1, $2)`, s.history, s.session)
		exec(`INSERT INTO runtime_instance (id, kind, user_id, request_id, prepared_revision, state) VALUES ($1, 'agent', 'alice', $2, $3, $4)`,
			s.session, s.session.String(), s.revision, s.state)
		exec(`INSERT INTO session (id, data, context_id, history_id, deletion_reason) VALUES ($1, $2, $1, $3, $4)`,
			s.session, lineSession(t, s.session.String()), s.history, s.reason)
	}
	exec(`INSERT INTO session_share (id, session_id, permission, token_hash, data, expires_at)
		VALUES ($1, $2, 'SESSION_SHARE_PERMISSION_READ_WRITE', '\x01', $3, now() + interval '1 day')`,
		id.shareWrite, id.session, lineShare(t, id.shareWrite.String(), id.session.String(), 2, 1700000100, 1800000000))
	exec(`INSERT INTO session_share (id, session_id, permission, token_hash, data)
		VALUES ($1, $2, 'SESSION_SHARE_PERMISSION_READ_ONLY', '\x02', $3)`,
		id.shareRead, id.session, lineShare(t, id.shareRead.String(), id.session.String(), 1, 1700000200, 0))
	exec(`INSERT INTO session_task (history_id, id, state, data, snapshot_atespace, snapshot_uri, snapshot_content_scope, history_sequence)
		VALUES ($1, 't1', 'TASK_STATE_COMPLETED', '\x00', 'team-a', 'store://task', 'FULL', 1)`, id.history)
	for _, scope := range []string{"DATA", "FULL", "DATA"} {
		exec(`INSERT INTO session_task_event (history_id, task_id, data, snapshot_atespace, snapshot_uri, snapshot_content_scope)
			VALUES ($1, 't1', '\x00', 'team-a', 'store://event-' || $2, $2)`, id.history, scope)
	}
	checkpoint := str(nil, 1, id.checkpoint.String())
	checkpoint = str(checkpoint, 2, id.session.String())
	checkpoint = str(checkpoint, 8, "before the tool ran")
	checkpoint = msg(checkpoint, 9, str(str(nil, 1, "tools"), 2, toolImageOCI))
	exec(`INSERT INTO session_checkpoint (id, source_session_id, user_id, request_id, head_task_id, history_sequence,
			snapshot_atespace, snapshot_uri, snapshot_content_scope, state, data, source_history_id, prepared_revision)
		VALUES ($1, $2, 'alice', 'c1', 't1', 1, 'team-a', 'store://checkpoint', 'FULL', 'READY', $3, $4, 'rev1')`,
		id.checkpoint, id.session, checkpoint, id.history)
	exec(`INSERT INTO session_push_registration (id, history_id, config_id, url, task_id, revision) VALUES ($1, $2, 'open', 'https://push.example/a', 't1', 2)`,
		id.open, id.history)
	exec(`INSERT INTO session_push_registration (id, history_id, config_id, url, task_id, closed_at) VALUES ($1, $2, 'closed', 'https://push.example/b', 't1', now())`,
		id.closed, id.history)
	var sequences []int64
	rows, err := conn.Query(ctx, `SELECT sequence FROM session_task_event WHERE history_id = $1 ORDER BY sequence`, id.history)
	require.NoError(t, err)
	sequences, err = pgx.CollectRows(rows, pgx.RowTo[int64])
	require.NoError(t, err)
	outbox := func(registration uuid.UUID, sequence int64, state string) {
		t.Helper()
		switch state {
		case "delivered":
			exec(`INSERT INTO session_push_outbox (id, registration_id, history_id, task_id, config_revision, source_event_sequence, payload, state, delivered_at)
				VALUES ($1, $2, $3, 't1', 1, $4, '\x01', 'delivered', now())`, uuid.New(), registration, id.history, sequence)
		case "sending":
			exec(`INSERT INTO session_push_outbox (id, registration_id, history_id, task_id, config_revision, source_event_sequence, payload, state, attempt_count, claim_token, lease_until)
				VALUES ($1, $2, $3, 't1', 2, $4, '\x01', 'sending', 1, $5, now())`, uuid.New(), registration, id.history, sequence, uuid.New())
		default:
			exec(`INSERT INTO session_push_outbox (id, registration_id, history_id, task_id, config_revision, source_event_sequence, payload, state)
				VALUES ($1, $2, $3, 't1', 2, $4, '\x01', $5)`, uuid.New(), registration, id.history, sequence, state)
		}
	}
	outbox(id.open, sequences[0], "delivered")
	outbox(id.open, sequences[1], "sending")
	outbox(id.open, sequences[2], "pending")
	outbox(id.closed, sequences[2], "pending")
	for key, user := range map[string]string{
		"team_a__NS__my_agent": "alice",
		"team-a__NS__my-agent": "bob",
		"my_agent":             "carol",
		"gone_agent":           "dave",
	} {
		exec(`INSERT INTO memory (agent_name, user_id, content, created_at) VALUES ($1, $2, 'remember ' || $2, now())`, key, user)
	}
	return id
}

func acquire(t *testing.T, ctx context.Context, pool *pgxpool.Pool, searchPath string) *pgxpool.Conn {
	t.Helper()
	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, "SET search_path = "+pgx.Identifier{searchPath}.Sanitize()+", public")
	require.NoError(t, err)
	return conn
}

func TestConvertLineDatabase(t *testing.T) {
	ctx := t.Context()
	config := startDB(t)
	require.NoError(t, migrations.RunUp(ctx, config, lineOneSources()))
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer pool.Close()
	conn := acquire(t, ctx, pool, schema)
	id := seed(t, ctx, conn)
	conn.Release()

	before, err := Inspect(ctx, pool, schema)
	require.NoError(t, err)
	require.Equal(t, ShapeLine, before.Shape)
	require.Equal(t, int64(1), before.Counts["memory_unresolved"])
	require.Equal(t, int64(0), before.Counts["memory_ambiguous"])
	require.Equal(t, int64(1), before.Counts["push_undelivered_closed"])

	require.NoError(t, migrations.RunUp(ctx, config, v1Sources(schema)))
	after, err := Inspect(ctx, pool, schema)
	require.NoError(t, err)
	require.Equal(t, ShapeV1, after.Shape)
	require.Empty(t, Compare(before, after))
	require.Equal(t, int64(0), after.Counts["sessions_undecodable"])
	require.Equal(t, int64(5), after.Counts["snapshot_snapshot_fidelity_volumes"])
	require.NoError(t, migrations.VerifyMigrated(ctx, config, v1Sources(schema)))

	conn = acquire(t, ctx, pool, schema)
	defer conn.Release()
	versions := func(table string) []int64 {
		rows, err := conn.Query(ctx, "SELECT version_id FROM "+table+" WHERE version_id > 0 ORDER BY version_id")
		require.NoError(t, err)
		v, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		require.NoError(t, err)
		return v
	}
	require.Equal(t, []int64{1, 2, 3}, versions("schema_migrations"), "core names upstream's versions only")
	require.Equal(t, lineVersions(t), versions("giantswarm_schema_migrations"), "the line's track runs every embedded migration")

	t.Run("sessions decode as kagent.api.v1", func(t *testing.T) {
		for session, uid := range map[uuid.UUID]string{id.session: "uid-1", id.deleted: ""} {
			var data []byte
			require.NoError(t, conn.QueryRow(ctx, "SELECT data FROM session WHERE id = $1", session).Scan(&data))
			decoded := &apiv1.Session{}
			require.NoError(t, proto.Unmarshal(data, decoded))
			require.Equal(t, "team-a", decoded.GetAgent().GetRef().GetNamespace())
			require.Equal(t, "my-agent", decoded.GetAgent().GetRef().GetName())
			require.Equal(t, uid, decoded.GetAgent().GetUid())
			require.Equal(t, "a conversation", decoded.GetName())
			require.Equal(t, int64(1700000000), decoded.GetCreatedAt().GetSeconds())
			require.Empty(t, decoded.ProtoReflect().GetUnknown())
			require.Equal(t, "nfs.csi.k8s.io", decoded.GetVolumeSource().GetVolume().GetCsiDriver())
			require.Equal(t, []string{"owner/repository", "owner/another"}, decoded.GetChanged())
			require.Len(t, decoded.GetToolImages(), 1)
			require.Equal(t, toolImageOCI, decoded.GetToolImages()[0].GetOci())
		}
		var reason string
		require.NoError(t, conn.QueryRow(ctx, "SELECT deletion_reason FROM session WHERE id = $1", id.deleted).Scan(&reason))
		require.Equal(t, "agent_deleted", reason)
	})

	t.Run("Given a 1.x session suspended while idle, when the migration runs, assert that it is READY and keeps its Actor's revision", func(t *testing.T) {
		states := map[uuid.UUID]string{}
		rows, err := conn.Query(ctx, "SELECT id, state FROM runtime_instance WHERE kind = 'agent'")
		require.NoError(t, err)
		for rows.Next() {
			var session uuid.UUID
			var state string
			require.NoError(t, rows.Scan(&session, &state))
			states[session] = state
		}
		require.NoError(t, rows.Err())
		require.Equal(t, map[uuid.UUID]string{
			id.session:   "RUNTIME_STATE_READY",
			id.deleted:   "RUNTIME_STATE_DELETED",
			id.suspended: "RUNTIME_STATE_READY",
		}, states)
		var revision string
		require.NoError(t, conn.QueryRow(ctx, "SELECT prepared_revision FROM runtime_instance WHERE id = $1", id.suspended).Scan(&revision))
		require.Equal(t, "rev1", revision)
	})

	t.Run("Given a 1.x checkpoint with tool images, when the migration runs, assert that the checkpoint decodes with its tool images", func(t *testing.T) {
		var data []byte
		require.NoError(t, conn.QueryRow(ctx, "SELECT data FROM session_checkpoint WHERE id = $1", id.checkpoint).Scan(&data))
		decoded := &apiv1.Checkpoint{}
		require.NoError(t, proto.Unmarshal(data, decoded))
		require.Empty(t, decoded.ProtoReflect().GetUnknown())
		require.Equal(t, id.checkpoint.String(), decoded.GetId())
		require.Equal(t, id.session.String(), decoded.GetSessionId())
		require.Equal(t, "before the tool ran", decoded.GetName())
		require.Len(t, decoded.GetToolImages(), 1)
		require.Equal(t, "tools", decoded.GetToolImages()[0].GetName())
		require.Equal(t, toolImageOCI, decoded.GetToolImages()[0].GetOci())
	})

	t.Run("shares keep their scope and timestamps", func(t *testing.T) {
		for share, want := range map[uuid.UUID]struct {
			writable         bool
			created, expires int64
		}{id.shareWrite: {true, 1700000100, 1800000000}, id.shareRead: {false, 1700000200, 0}} {
			var data []byte
			var writable bool
			require.NoError(t, conn.QueryRow(ctx, `SELECT s.data, c.writable FROM session_share s
				JOIN session_share_scope c ON c.share_id = s.id WHERE s.id = $1`, share).Scan(&data, &writable))
			decoded := &apiv1.SessionShare{}
			require.NoError(t, proto.Unmarshal(data, decoded))
			require.Equal(t, want.writable, writable)
			require.Equal(t, share.String(), decoded.GetId())
			require.Equal(t, want.created, decoded.GetCreatedAt().GetSeconds())
			require.Equal(t, want.expires, decoded.GetExpiresAt().GetSeconds())
			require.Empty(t, decoded.ProtoReflect().GetUnknown())
		}
	})

	t.Run("the undelivered push backlog is armed once", func(t *testing.T) {
		var pending int64
		var armedClosed bool
		require.NoError(t, conn.QueryRow(ctx, `SELECT pending_event_sequence FROM session_push_registration WHERE id = $1`, id.open).Scan(&pending))
		var newest int64
		require.NoError(t, conn.QueryRow(ctx, `SELECT max(sequence) FROM session_task_event WHERE history_id = $1`, id.history).Scan(&newest))
		require.Equal(t, newest, pending)
		require.NoError(t, conn.QueryRow(ctx, `SELECT pending_event_sequence IS NOT NULL FROM session_push_registration WHERE id = $1`, id.closed).Scan(&armedClosed))
		require.False(t, armedClosed, "a closed registration delivers nothing")
	})

	t.Run("memory takes upstream's keys", func(t *testing.T) {
		rows, err := conn.Query(ctx, "SELECT user_id || '=' || agent_name FROM memory ORDER BY user_id")
		require.NoError(t, err)
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		require.Equal(t, []string{"alice=team-a/my-agent", "bob=team-a/my-agent", "carol=team-a/my-agent", "dave=gone_agent"}, got)
	})

	t.Run("credentials bind origins", func(t *testing.T) {
		var got string
		require.NoError(t, conn.QueryRow(ctx, "SELECT credentials::text FROM runtime_revision WHERE revision = 'rev1'").Scan(&got))
		require.JSONEq(t, `[
			{"header":"Authorization","origin":"https://api.example.com","uri":"ate-secret://k8s.io/default/team-a/api/token"},
			{"header":"Authorization","origin":"https://api.example.com:8443","uri":"ate-secret://k8s.io/default/team-a/api/token"},
			{"header":"X-Key","origin":"https://unlisted.example.com","uri":"ate-secret://k8s.io/default/team-a/key/value"},
			{"header":"X-Other","origin":"https://other.example.com","uri":"ate-secret://k8s.io/default/team-a/other/value"}
		]`, got, "a hostname becomes each origin of the revision's destinations with that host, else https://<hostname>; the Session provider's binding is gone")
	})

	t.Run("the controller decodes the converted egress base", func(t *testing.T) {
		requireDecodableCredentials(t, ctx, conn, "rev1")
	})

	t.Run("a second run changes nothing", func(t *testing.T) {
		require.NoError(t, migrations.RunUp(ctx, config, v1Sources(schema)))
		again, err := Inspect(ctx, pool, schema)
		require.NoError(t, err)
		require.Equal(t, after, again)
	})

	t.Run("the schema equals a new database's", func(t *testing.T) {
		require.NoError(t, migrations.RunUp(ctx, config, v1Sources("fresh")))
		converted := catalog(t, ctx, pool, schema)
		fresh := catalog(t, ctx, pool, "fresh")
		var missing, extra []string
		for _, line := range fresh {
			if !slices.Contains(converted, line) {
				missing = append(missing, line)
			}
		}
		for _, line := range converted {
			if !slices.Contains(fresh, line) {
				extra = append(extra, line)
			}
		}
		require.Empty(t, missing, "in a new database, not in the converted one")
		require.Empty(t, extra, "in the converted database, not in a new one")
	})
}

// catalog lists the tables, columns, constraints, indexes, views and sequences
// of a schema in a form that names no schema and no generated constraint name.
func catalog(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) []string {
	t.Helper()
	conn := acquire(t, ctx, pool, name)
	defer conn.Release()
	query := func(q string) []string {
		rows, err := conn.Query(ctx, q, name)
		require.NoError(t, err)
		out, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		return out
	}
	var all []string
	all = append(all, query(`SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' null=' || is_nullable
		|| ' default=' || COALESCE(column_default, '') FROM information_schema.columns
		WHERE table_schema = $1 AND table_name NOT LIKE '%schema_migrations'`)...)
	all = append(all, query(`SELECT 'constraint ' || c.relname || ' ' || k.contype::text || ' ' || pg_get_constraintdef(k.oid)
		FROM pg_constraint k JOIN pg_class c ON c.oid = k.conrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname NOT LIKE '%schema_migrations'`)...)
	all = append(all, query(`SELECT 'index ' || tablename || ' ' || replace(indexdef, schemaname || '.', '') FROM pg_indexes
		WHERE schemaname = $1 AND tablename NOT LIKE '%schema_migrations'`)...)
	all = append(all, query(`SELECT 'view ' || c.relname || ' ' || pg_get_viewdef(c.oid) FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = $1 AND c.relkind = 'v'`)...)
	all = append(all, query(`SELECT 'sequence ' || sequencename FROM pg_sequences WHERE schemaname = $1`)...)
	for i, line := range all {
		all[i] = strings.Join(strings.Fields(line), " ")
	}
	slices.Sort(all)
	return all
}

// requireDecodableCredentials decodes a revision's credentials the way the
// controller reads its egress base.
func requireDecodableCredentials(t *testing.T, ctx context.Context, conn *pgxpool.Conn, revision string) {
	t.Helper()
	var credentials []egress.Credential
	require.NoError(t, conn.QueryRow(ctx, "SELECT credentials FROM runtime_revision WHERE revision = $1", revision).Scan(&credentials))
	_, err := egress.CanonicalCredentials(credentials)
	require.NoError(t, err)
}

// lineSourcesBefore returns the line's track without its migrations from
// version on: what an earlier 2.0 release ran.
func lineSourcesBefore(t *testing.T, target string, version int64) []migrations.Source {
	t.Helper()
	sources := migrations.LineSources(target)
	earlier := fstest.MapFS{}
	for i := range sources {
		entries, err := fs.ReadDir(sources[i].FS, sources[i].Dir)
		require.NoError(t, err)
		for _, entry := range entries {
			number, err := strconv.ParseInt(strings.SplitN(entry.Name(), "_", 2)[0], 10, 64)
			require.NoError(t, err)
			if number >= version {
				continue
			}
			body, err := fs.ReadFile(sources[i].FS, sources[i].Dir+"/"+entry.Name())
			require.NoError(t, err)
			earlier[sources[i].Dir+"/"+entry.Name()] = &fstest.MapFile{Data: body}
		}
		sources[i].FS = earlier
	}
	return sources
}

func TestRepairConvertedSessionProviderCredential(t *testing.T) {
	t.Run("Given a database an earlier 2.0 release converted with the 1.x ChatGPT Session provider's binding, when the migrations run again, assert that the binding is gone and the Secret bindings stay", func(t *testing.T) {
		ctx := t.Context()
		config := startDB(t)
		require.NoError(t, migrations.RunUp(ctx, config, lineOneSources()))
		pool, err := pgxpool.NewWithConfig(ctx, config)
		require.NoError(t, err)
		defer pool.Close()
		conn := acquire(t, ctx, pool, schema)
		seed(t, ctx, conn)
		conn.Release()

		require.NoError(t, migrations.RunUp(ctx, config, lineSourcesAndCore(t, schema, 7)))
		conn = acquire(t, ctx, pool, schema)
		defer conn.Release()
		var sessionBound bool
		require.NoError(t, conn.QueryRow(ctx,
			`SELECT credentials @> '[{"origin":"https://chatgpt.com","fromSession":true}]' FROM runtime_revision WHERE revision = 'rev1'`).Scan(&sessionBound))
		require.True(t, sessionBound, "an earlier release carries the binding into the converted revision")

		require.NoError(t, migrations.RunUp(ctx, config, v1Sources(schema)))
		var got string
		require.NoError(t, conn.QueryRow(ctx, "SELECT credentials::text FROM runtime_revision WHERE revision = 'rev1'").Scan(&got))
		require.JSONEq(t, `[
			{"header":"Authorization","origin":"https://api.example.com","uri":"ate-secret://k8s.io/default/team-a/api/token"},
			{"header":"Authorization","origin":"https://api.example.com:8443","uri":"ate-secret://k8s.io/default/team-a/api/token"},
			{"header":"X-Key","origin":"https://unlisted.example.com","uri":"ate-secret://k8s.io/default/team-a/key/value"},
			{"header":"X-Other","origin":"https://other.example.com","uri":"ate-secret://k8s.io/default/team-a/other/value"}
		]`, got)
		requireDecodableCredentials(t, ctx, conn, "rev1")
	})

	t.Run("Given a revision whose credentials all carry a source, when the migrations run, assert that its credentials are unchanged", func(t *testing.T) {
		ctx := t.Context()
		config := startDB(t)
		require.NoError(t, migrations.RunUp(ctx, config, lineSourcesAndCore(t, schema, 7)))
		pool, err := pgxpool.NewWithConfig(ctx, config)
		require.NoError(t, err)
		defer pool.Close()
		conn := acquire(t, ctx, pool, schema)
		defer conn.Release()
		const credentials = `[{"origin":"https://api.example.com","header":"authorization","prefix":"Bearer ","uri":"ate-secret://k8s.io/default/team-a/api/token"},` +
			`{"origin":"https://muster.example.com","header":"authorization","prefix":"Bearer ","actorJwt":{"audiences":["muster"],"expirationSeconds":900}}]`
		_, err = conn.Exec(ctx, `INSERT INTO runtime_revision (revision, kind, namespace, source_snapshot, actor_template_atespace, actor_template_name,
				egress_destinations, credentials)
			VALUES ('rev1', 'agent', 'team-a', '{}', 'team-a', 'tmpl1', '{https://api.example.com,https://muster.example.com}', $1)`, credentials)
		require.NoError(t, err)

		require.NoError(t, migrations.RunUp(ctx, config, v1Sources(schema)))
		var got string
		require.NoError(t, conn.QueryRow(ctx, "SELECT credentials::text FROM runtime_revision WHERE revision = 'rev1'").Scan(&got))
		require.JSONEq(t, credentials, got)
		requireDecodableCredentials(t, ctx, conn, "rev1")
	})
}

func lineSourcesAndCore(t *testing.T, target string, version int64) []migrations.Source {
	t.Helper()
	return append(migrations.BuiltinSourcesInSchema(true, target, vectorSchema), lineSourcesBefore(t, target, version)...)
}

// A memory row naming an Agent without its namespace, when several namespaces
// hold an Agent of that name, cannot be keyed: the conversion refuses and the
// database stays as the line left it.
func TestAmbiguousMemoryRefusesTheConversion(t *testing.T) {
	ctx := t.Context()
	config := startDB(t)
	require.NoError(t, migrations.RunUp(ctx, config, lineOneSources()))
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer pool.Close()
	conn := acquire(t, ctx, pool, schema)
	seed(t, ctx, conn)
	_, err = conn.Exec(ctx, `INSERT INTO runtime_revision (revision, kind, namespace, source_snapshot, actor_template_atespace, actor_template_name)
		VALUES ('rev2', 'agent', 'team-b', '{}', 'team-b', 'tmpl2')`)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `INSERT INTO agent_revision (revision, agent_name, agent_uid, agent_card) VALUES ('rev2', 'my-agent', 'uid-2', '\x00')`)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `INSERT INTO agent_definition (namespace, agent_name, agent_uid, desired_revision) VALUES ('team-b', 'my-agent', 'uid-2', 'rev2')`)
	require.NoError(t, err)
	conn.Release()

	before, err := Inspect(ctx, pool, schema)
	require.NoError(t, err)
	require.Equal(t, int64(1), before.Counts["memory_ambiguous"])
	err = migrations.RunUp(ctx, config, v1Sources(schema))
	require.ErrorContains(t, err, "several namespaces hold an agent of that name")
	after, err := Inspect(ctx, pool, schema)
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestLineReleaseCheck(t *testing.T) {
	t.Run("Given a database a 1.x release before v1.23.0 migrated, when the 2.0 migrations run, assert that they are refused before any source writes", func(t *testing.T) {
		ctx := t.Context()
		config := startDB(t)
		migrateLineOneCoreUpTo(t, config, 6)
		pool, err := pgxpool.NewWithConfig(ctx, config)
		require.NoError(t, err)
		defer pool.Close()
		before := schemaTables(t, pool)

		_, err = Inspect(ctx, pool, schema)
		require.ErrorIs(t, err, migrations.ErrLineReleaseTooOld, "the dry run reports the refusal")
		err = migrations.RunUp(ctx, config, v1Sources(schema))

		require.ErrorIs(t, err, migrations.ErrLineReleaseTooOld)
		require.ErrorContains(t, err, "upgrade to kagent 1.34 first")
		require.Equal(t, before, schemaTables(t, pool), "nothing is written before the refusal")
		require.NotContains(t, before, "giantswarm_schema_migrations")
	})

	t.Run("Given a database a 1.x release from v1.23.0 to v1.26 migrated, when the 2.0 migrations run, assert that it converts", func(t *testing.T) {
		ctx := t.Context()
		config := startDB(t)
		migrateLineOneCoreUpTo(t, config, 7)

		require.NoError(t, migrations.RunUp(ctx, config, v1Sources(schema)))

		pool, err := pgxpool.NewWithConfig(ctx, config)
		require.NoError(t, err)
		defer pool.Close()
		report, err := Inspect(ctx, pool, schema)
		require.NoError(t, err)
		require.Equal(t, ShapeV1, report.Shape)
		require.NoError(t, migrations.VerifyMigrated(ctx, config, v1Sources(schema)))
	})
}

// migrateLineOneCoreUpTo migrates the line's 1.x core track up to version and
// the vector track, with no giantswarm track: the shape releases before
// v1.25.0 leave.
func migrateLineOneCoreUpTo(t *testing.T, config *pgxpool.Config, version int64) {
	t.Helper()
	ctx := t.Context()
	sources := lineOneSources()
	require.NoError(t, migrations.WithProvider(ctx, config, sources[0], func(p *goose.Provider) error {
		_, err := p.UpTo(ctx, version)
		return err
	}))
	require.NoError(t, migrations.RunUp(ctx, config, sources[1:2]))
}

func schemaTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT table_name FROM information_schema.tables WHERE table_schema = $1 ORDER BY 1`, schema)
	require.NoError(t, err)
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	return names
}

func TestMemoryKey(t *testing.T) {
	namespaces := map[string][]string{"my-agent": {"team-a"}, "twin": {"a", "b", "a"}}
	for key, want := range map[string]struct {
		key   string
		state int
	}{
		"team_a__NS__my_agent": {"team-a/my-agent", keyResolved},
		"team-a__NS__my-agent": {"team-a/my-agent", keyResolved},
		"team-a/my-agent":      {"team-a/my-agent", keyResolved},
		"my_agent":             {"team-a/my-agent", keyResolved},
		"twin":                 {"twin", keyAmbiguous},
		"gone":                 {"gone", keyUnresolved},
	} {
		got, state := MemoryKey(key, namespaces)
		require.Equal(t, want.key, got, key)
		require.Equal(t, want.state, state, key)
	}
}

// lineVersions lists the versions of the line's embedded migrations.
func lineVersions(t *testing.T) []int64 {
	t.Helper()
	entries, err := fs.ReadDir(migrations.LineFS, "giantswarm")
	require.NoError(t, err)
	var out []int64
	for _, entry := range entries {
		version, _, ok := strings.Cut(entry.Name(), "_")
		if !ok || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		v, err := strconv.ParseInt(version, 10, 64)
		require.NoError(t, err)
		out = append(out, v)
	}
	return out
}
