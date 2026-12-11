package agentplugins

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kagent-dev/kagent/go/api/agentplugin"
)

func TestMaterializeReusesReorderedSources(t *testing.T) {
	store := newPackageStore(map[string]revision{"pinned": {files: map[string]string{
		"first/SKILL.md":                      "# First",
		"second/SKILL.md":                     "# Second",
		"plugin-a/.claude-plugin/plugin.json": `{"name":"plugin-a"}`,
		"plugin-b/.claude-plugin/plugin.json": `{"name":"plugin-b"}`,
	}}})
	resources := agentplugin.Resources{
		Skills: []agentplugin.Skill{
			{Name: "first", Source: gitSource("pinned", "first")},
			{Name: "second", Source: gitSource("pinned", "second")},
			{Name: "alias", Source: gitSource("pinned", "first")},
		},
		Plugins: []agentplugin.Bundle{{Source: gitSource("pinned", "plugin-a")}, {Source: gitSource("pinned", "plugin-b")}},
	}
	paths := Paths{Packages: t.TempDir(), Skills: t.TempDir()}
	initial, err := store.materialize(t, resources, paths)
	require.NoError(t, err)
	require.Len(t, store.fetched, 1, "sources from one commit share a fetch")
	slices.Reverse(resources.Skills)
	slices.Reverse(resources.Plugins)

	reordered, err := store.materialize(t, resources, paths)

	require.NoError(t, err)
	require.Len(t, store.fetched, 1, "cached sources must not be fetched again")
	require.ElementsMatch(t, initial.ClaudeFormatPluginRoots(), reordered.ClaudeFormatPluginRoots())
	for name, want := range map[string]string{"first": "# First", "second": "# Second", "alias": "# First"} {
		content, err := os.ReadFile(filepath.Join(paths.Skills, name, "SKILL.md"))
		require.NoError(t, err)
		require.Equal(t, want, string(content))
	}
	entries, err := os.ReadDir(paths.Packages)
	require.NoError(t, err)
	require.Len(t, entries, 1, "sources from one commit share a cache entry")
}

func TestPrivateGitRestoresFromPreparedVolume(t *testing.T) {
	repository, commit := commitFiles(t, map[string]string{"review/SKILL.md": "# Prepared review"})
	source := agentplugin.Source{Git: &agentplugin.GitSource{URL: repository, Commit: commit, Authenticated: true}, Path: "review"}
	resources := agentplugin.Resources{Skills: []agentplugin.Skill{{Name: "review", Source: source}}}
	for _, durablePackages := range []bool{false, true} {
		t.Run(fmt.Sprintf("durablePackages=%t", durablePackages), func(t *testing.T) {
			volume := t.TempDir()
			paths := func(volume string) Paths {
				if durablePackages {
					return Paths{Packages: filepath.Join(volume, "packages"), Skills: t.TempDir()}
				}
				return restartPaths(t, volume)
			}
			_, err := Materialize(t.Context(), resources, paths(volume))
			require.NoError(t, err)
			fork := t.TempDir()
			require.NoError(t, os.CopyFS(fork, os.DirFS(volume)))
			for _, restored := range []string{volume, fork} {
				restoredPaths := paths(restored)
				_, err := materialize(t.Context(), resources, restoredPaths, func(context.Context, agentplugin.Source, string) error {
					t.Fatal("restored private source triggered a fetch")
					return nil
				})
				require.NoError(t, err)
				content, err := os.ReadFile(filepath.Join(restoredPaths.Skills, "review", "SKILL.md"))
				require.NoError(t, err)
				require.Equal(t, "# Prepared review", string(content))
			}
		})
	}
}

func TestMaterializeTriesAFailedArtifactOnce(t *testing.T) {
	store := newPackageStore(map[string]revision{"pinned": {files: map[string]string{
		"review/SKILL.md": "# Review",
		"triage/SKILL.md": "# Triage",
		"deploy/SKILL.md": "# Deploy",
	}}})
	resources := agentplugin.Resources{Skills: []agentplugin.Skill{
		{Name: "review", Source: gitSource("pinned", "review")},
		{Name: "triage", Source: gitSource("pinned", "triage")},
		{Name: "deploy", Source: gitSource("pinned", "deploy")},
	}}
	durable := t.TempDir()
	_, err := store.materialize(t, resources, restartPaths(t, durable))
	require.NoError(t, err)
	delete(store.revisions, "pinned")
	store.fetched = nil
	paths := restartPaths(t, durable)

	_, err = store.materialize(t, resources, paths)

	require.NoError(t, err, "every skill has a durable copy")
	require.Equal(t, []string{"pinned"}, store.fetched, "an artifact that failed to fetch is not tried again for its other sources")
	for name, want := range map[string]string{"review": "# Review", "triage": "# Triage", "deploy": "# Deploy"} {
		content, err := os.ReadFile(filepath.Join(paths.Skills, name, "SKILL.md"))
		require.NoError(t, err)
		require.Equal(t, want, string(content))
	}
}

func TestMaterializeDoesNotPublishFailedFetch(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		revision string
		path     string
	}{
		{name: "Given an unavailable revision, when fetching a new pin, assert that the previous cache survives", revision: "missing"},
		{name: "Given a fetch that fails after writing files, when fetching it, assert that it is not published", revision: "partial"},
		{name: "Given a package without a skill, when fetching it, assert that it is not published", revision: "current", path: "incomplete"},
		{name: "Given a missing selected directory, when fetching it, assert that it is not published", revision: "current", path: "missing-path"},
		{name: "Given a traversal path, when fetching it, assert that it is not published", revision: "current", path: "../outside"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			store := newPackageStore(map[string]revision{
				"current": {files: map[string]string{"SKILL.md": "# Current", "incomplete/README.md": "No skill"}},
				"partial": {files: map[string]string{"SKILL.md": "# Partial"}, err: errors.New("connection reset")},
			})
			resources := agentplugin.Resources{Skills: []agentplugin.Skill{{Name: "review", Source: gitSource("current", "")}}}
			paths := Paths{Packages: t.TempDir(), Skills: t.TempDir()}
			_, err := store.materialize(t, resources, paths)
			require.NoError(t, err)
			initial, err := os.ReadDir(paths.Packages)
			require.NoError(t, err)

			_, err = store.materialize(t, agentplugin.Resources{Skills: []agentplugin.Skill{{Name: "review", Source: gitSource(scenario.revision, scenario.path)}}}, paths)

			require.Error(t, err)
			remaining, err := os.ReadDir(paths.Packages)
			require.NoError(t, err)
			require.Len(t, remaining, 1, "failed downloads must not leave published or staged entries")
			require.Equal(t, initial[0].Name(), remaining[0].Name())
			fetched := len(store.fetched)
			_, err = store.materialize(t, resources, paths)
			require.NoError(t, err)
			require.Len(t, store.fetched, fetched, "the previous cache entry must be reused")
			content, err := os.ReadFile(filepath.Join(paths.Skills, "review", "SKILL.md"))
			require.NoError(t, err)
			require.Equal(t, "# Current", string(content))
		})
	}
}

func TestMaterializeRepairsIncompleteCache(t *testing.T) {
	store := newPackageStore(map[string]revision{"pinned": {files: map[string]string{"selected/SKILL.md": "# Current"}}})
	resources := agentplugin.Resources{Skills: []agentplugin.Skill{{Name: "review", Source: gitSource("pinned", "selected")}}}
	paths := Paths{Packages: t.TempDir(), Skills: t.TempDir()}
	_, err := store.materialize(t, resources, paths)
	require.NoError(t, err)
	entries, err := os.ReadDir(paths.Packages)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.NoError(t, os.Remove(filepath.Join(paths.Packages, entries[0].Name(), "selected", "SKILL.md")))

	_, err = store.materialize(t, resources, paths)

	require.NoError(t, err)
	require.Equal(t, []string{"pinned", "pinned"}, store.fetched)
	content, err := os.ReadFile(filepath.Join(paths.Skills, "review", "SKILL.md"))
	require.NoError(t, err)
	require.Equal(t, "# Current", string(content))
}

func TestMaterializePrunesOnlyOwnedUnusedCacheEntries(t *testing.T) {
	paths := Paths{Packages: t.TempDir(), Skills: t.TempDir()}
	for _, name := range []string{"source-" + strings.Repeat("a", 64), ".fetch-interrupted", "standalone-0", "plugin-1", "subagents", "other"} {
		root := filepath.Join(paths.Packages, name)
		require.NoError(t, os.Mkdir(root, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, "SKILL.md"), []byte("# Previous"), 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(paths.Packages, "plugin-1.source"), []byte("previous"), 0o644))

	_, err := Materialize(t.Context(), agentplugin.Resources{}, paths)

	require.NoError(t, err)
	entries, err := os.ReadDir(paths.Packages)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, name := range []string{"subagents", "other"} {
		content, err := os.ReadFile(filepath.Join(paths.Packages, name, "SKILL.md"))
		require.NoError(t, err)
		require.Equal(t, "# Previous", string(content))
	}
}

func TestMaterializeKeysS3CacheByVersion(t *testing.T) {
	store := newPackageStore(map[string]revision{
		"first":  {files: map[string]string{"SKILL.md": "# First"}},
		"second": {files: map[string]string{"SKILL.md": "# Second"}},
	})
	source := agentplugin.S3Source{Endpoint: "https://s3.example.com", Bucket: "skills", Key: "review.zip", VersionID: "first", Region: "us-east-1"}
	resources := agentplugin.Resources{Skills: []agentplugin.Skill{{Name: "review", Source: agentplugin.Source{S3: &source}}}}
	paths := Paths{Packages: t.TempDir(), Skills: t.TempDir()}
	for range 2 {
		_, err := store.materialize(t, resources, paths)
		require.NoError(t, err)
	}
	require.Equal(t, []string{"first"}, store.fetched, "the same S3 version must reuse its cached archive")
	source.VersionID = "second"

	_, err := store.materialize(t, resources, paths)

	require.NoError(t, err)
	require.Equal(t, []string{"first", "second"}, store.fetched)
	content, err := os.ReadFile(filepath.Join(paths.Skills, "review", "SKILL.md"))
	require.NoError(t, err)
	require.Equal(t, "# Second", string(content))
	entries, err := os.ReadDir(paths.Packages)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

// revision is what a fake fetch of one Git commit or S3 version writes before
// returning err.
type revision struct {
	files map[string]string
	err   error
}

// packageStore stands in for Git and S3 and records each fetched revision.
type packageStore struct {
	revisions map[string]revision
	fetched   []string
}

func newPackageStore(revisions map[string]revision) *packageStore {
	return &packageStore{revisions: revisions}
}

func gitSource(commit, path string) agentplugin.Source {
	return agentplugin.Source{Git: &agentplugin.GitSource{URL: "https://git.example.com/plugins.git", Commit: commit}, Path: path}
}

func (s *packageStore) materialize(t *testing.T, resources agentplugin.Resources, paths Paths) (Materialization, error) {
	t.Helper()
	return materialize(t.Context(), resources, paths, s.fetch)
}

func (s *packageStore) fetch(_ context.Context, source agentplugin.Source, staging string) error {
	var name string
	switch {
	case source.Git != nil:
		name = source.Git.Commit
	case source.S3 != nil:
		name = source.S3.VersionID
	}
	s.fetched = append(s.fetched, name)
	fetched, ok := s.revisions[name]
	if !ok {
		return fmt.Errorf("revision %q not found", name)
	}
	for path, content := range fetched.files {
		path = filepath.Join(staging, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return fetched.err
}
