package lineconvert

import (
	"embed"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/kagent-dev/kagent/go/core/pkg/migrations"
)

//go:embed testdata/core-1.2
var agentInstanceFS embed.FS

func TestAgentInstanceBaseline(t *testing.T) {
	for _, legacySchema := range []string{"public", "tenant"} {
		t.Run(legacySchema, func(t *testing.T) {
			ctx := t.Context()
			config := startDB(t)
			source := migrations.Source{
				Name: "core", Schema: legacySchema, TrackingTable: "schema_migrations",
				FS: agentInstanceFS, Dir: "testdata/core-1.2",
			}
			require.NoError(t, migrations.RunUp(ctx, config, []migrations.Source{source}))
			pool, err := pgxpool.NewWithConfig(ctx, config)
			require.NoError(t, err)
			defer pool.Close()

			target := legacySchema
			if legacySchema == "public" {
				target = schema
			} else {
				// A namesake in public can belong to another application.
				_, err := pool.Exec(ctx, "CREATE TABLE public.agent_instance (id bigint)")
				require.NoError(t, err)
				report, err := Inspect(ctx, pool, schema)
				require.NoError(t, err)
				require.Equal(t, ShapeEmpty, report.Shape)
			}
			sources := v1Sources(target)
			_, err = Inspect(ctx, pool, target)
			require.ErrorIs(t, err, migrations.ErrLegacyBaseline)
			require.ErrorIs(t, migrations.VerifyMigrated(ctx, config, sources), migrations.ErrLegacyBaseline)
			require.ErrorIs(t, migrations.RunUp(ctx, config, sources), migrations.ErrLegacyBaseline)

			var untouched bool
			err = pool.QueryRow(ctx, "SELECT to_regclass($1) IS NULL AND to_regclass($2) IS NULL",
				pgx.Identifier{target, "session"}.Sanitize(), pgx.Identifier{target, "giantswarm_schema_migrations"}.Sanitize()).Scan(&untouched)
			require.NoError(t, err)
			require.True(t, untouched)
			rows, err := pool.Query(ctx, "SELECT version_id FROM "+pgx.Identifier{legacySchema, source.TrackingTable}.Sanitize()+" WHERE is_applied ORDER BY version_id")
			require.NoError(t, err)
			versions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
			require.NoError(t, err)
			require.Equal(t, []int64{0, 1, 2}, versions)
		})
	}
}
