package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kagent-dev/kagent/go/core/pkg/consts"
)

// LineFS embeds the Giant Swarm line's own migrations: the schema its carried
// patches add, kept out of upstream's core source, which upstream rewrites in
// place before its release.
//
//go:embed giantswarm
var LineFS embed.FS

const lineTrackingTable = "giantswarm_schema_migrations"

// ErrLegacyBaseline identifies the AgentInstance-era database layout.
var ErrLegacyBaseline = errors.New("the kagent database holds the AgentInstance schema: point the controller at a fresh database and retain the old database")

// CheckLegacyBaseline checks the target schema and the original public layout
// before the core track can mistake their shared Goose version for its own.
func CheckLegacyBaseline(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	var legacy bool
	err := pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM pg_catalog.pg_tables
		WHERE schemaname IN ($1, 'public') AND tablename IN ('agent_instance', 'agent_instance_checkpoint')
		GROUP BY schemaname
		HAVING (schemaname = $1 AND bool_or(tablename = 'agent_instance')) OR count(*) = 2
	)`, schema).Scan(&legacy)
	if err != nil {
		return fmt.Errorf("check for the AgentInstance schema: %w", err)
	}
	if legacy {
		return ErrLegacyBaseline
	}
	return nil
}

// LineSources returns the line's migration source in schema (the default
// table schema when empty), for app.Options.ExtraMigrations: it runs after the
// built-in sources, whose tables it alters.
func LineSources(schema string) []Source {
	if schema == "" {
		schema = consts.DefaultPostgresTableSchema
	}
	return []Source{{
		Name:          "giantswarm",
		Schema:        schema,
		TrackingTable: lineTrackingTable,
		FS:            LineFS,
		Dir:           "giantswarm",
	}}
}
