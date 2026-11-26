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

// ErrLineReleaseTooOld identifies a database last migrated by a 1.x release
// older than the schema giantswarm/000003 converts.
var ErrLineReleaseTooOld = errors.New("the kagent database was last migrated by a 1.x release older than v1.23.0: upgrade to kagent 1.34 first, then to this release")

const (
	lineConversionVersion = 3
	lineCoreFirstVersion  = 4
	lineCoreLastVersion   = 7
)

// CheckLineRelease refuses a database the line's 1.x controller migrated
// unless it holds every core version up to the line's last, 7: the shape
// giantswarm/000003 converts. Releases v1.23.0 to v1.34 all leave that shape.
// A database giantswarm/000003 already converted, or one the core track
// created, passes.
func CheckLineRelease(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	var coreTable, lineTable *string
	err := pool.QueryRow(ctx, `SELECT to_regclass(format('%I.%I', $1::text, $2::text))::text,
		to_regclass(format('%I.%I', $1::text, $3::text))::text`,
		schema, coreTrackingTable, lineTrackingTable).Scan(&coreTable, &lineTable)
	if err != nil {
		return fmt.Errorf("look up the migration tracking tables: %w", err)
	}
	if coreTable == nil {
		return nil
	}
	if lineTable != nil {
		var converted bool
		err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+*lineTable+` WHERE version_id = $1 AND is_applied)`,
			lineConversionVersion).Scan(&converted)
		if err != nil {
			return fmt.Errorf("read the line's migration versions: %w", err)
		}
		if converted {
			return nil
		}
	}
	var lineVersions, coreVersions int
	err = pool.QueryRow(ctx, `SELECT
			count(DISTINCT version_id) FILTER (WHERE version_id BETWEEN $1 AND $2),
			count(DISTINCT version_id) FILTER (WHERE version_id BETWEEN 1 AND $2)
		FROM `+*coreTable+` WHERE is_applied`,
		lineCoreFirstVersion, lineCoreLastVersion).Scan(&lineVersions, &coreVersions)
	if err != nil {
		return fmt.Errorf("read the core migration versions: %w", err)
	}
	if lineVersions > 0 && coreVersions < lineCoreLastVersion {
		return ErrLineReleaseTooOld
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
		PreCheck: func(ctx context.Context, pool *pgxpool.Pool) error {
			return CheckLineRelease(ctx, pool, schema)
		},
	}}
}
