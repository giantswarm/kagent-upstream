package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/kagent-dev/kagent/go/api/adk"
	"github.com/stretchr/testify/require"
)

func TestPrepareUsesDeclaredCredentialHelper(t *testing.T) {
	for _, subprocess := range []bool{false, true} {
		for _, configured := range []bool{false, true} {
			t.Run(fmt.Sprintf("subprocess=%t/configured=%t", subprocess, configured), func(t *testing.T) {
				f := newForge(t, "e2e/alpha")
				credentials := make(chan [2]string, 4)
				server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
					username, password, authenticated := request.BasicAuth()
					if !authenticated {
						writer.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
						writer.WriteHeader(http.StatusUnauthorized)
						return
					}
					credentials <- [2]string{username, password}
					writer.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
					service := "# service=git-upload-pack\n"
					fmt.Fprintf(writer, "%04x%s00000000", len(service)+4, service)
				}))
				defer server.Close()
				gitIn(t, filepath.Join(f.mirrors, "e2e/alpha.git"), "remote", "set-url", "origin", server.URL+"/e2e/alpha.git")
				environment := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", prepareRequestedEnv + "=1"}
				if configured {
					environment = append(environment, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=credential.helper", "GIT_CONFIG_VALUE_0=!f() { test \"$1\" = get && printf 'username=fixture\\npassword=declared-sentinel\\n'; }; f")
				}
				options := Options{Environment: environment}
				var report Report
				var err error
				if subprocess {
					report, err = PrepareAs(t.Context(), f.dispatch("e2e/alpha"), options, nil, os.Args[0])
				} else {
					report, err = Prepare(t.Context(), f.dispatch("e2e/alpha"), options)
				}
				require.NoError(t, err)
				if configured {
					require.Empty(t, report.Problems)
					require.Equal(t, []string{"e2e/alpha"}, report.Fetched)
					select {
					case credential := <-credentials:
						require.Equal(t, [2]string{"fixture", "declared-sentinel"}, credential)
					default:
						t.Fatal("workspace setup sent no authenticated git request")
					}
				} else {
					require.Len(t, report.Problems, 1)
					require.Empty(t, credentials)
				}
			})
		}
	}
}

// prepareRequestedEnv makes the test binary the harness binary PrepareAs
// runs: it answers the one request on its standard input, as the harness
// does for PrepareSubcommand.
const prepareRequestedEnv = "WORKSPACE_TEST_PREPARE_REQUESTED"

func TestMain(m *testing.M) {
	if os.Getenv(prepareRequestedEnv) == "1" {
		if err := PrepareRequested(context.Background(), os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestDispatchFrom(t *testing.T) {
	require.Equal(t, Dispatch{}, DispatchFrom(t.Context()), "a call without a dispatch")
	ctx, _ := a2asrv.NewCallContext(t.Context(), a2asrv.NewServiceParams(map[string][]string{
		adk.WorkingDirectoryHeader:    {"/workspace"},
		adk.MirrorsDirectoryHeader:    {"/mirrors"},
		adk.ChangedRepositoriesHeader: {"e2e/alpha, e2e/beta", "e2e/beta,../escape,e2e,a/b/c,", "e2e/gamma"},
	}))
	require.Equal(t, Dispatch{
		Directory: "/workspace", Mirrors: "/mirrors",
		Changed: []string{"e2e/alpha", "e2e/beta", "e2e/gamma"},
		Ignored: []string{"../escape", "e2e", "a/b/c"},
	}, DispatchFrom(ctx))
}

func TestActorJWTHosts(t *testing.T) {
	for _, test := range []struct {
		name   string
		values []string
		want   []string
	}{
		{name: "none"},
		{name: "one", values: []string{"muster.example.svc"}, want: []string{"muster.example.svc"}},
		{name: "joined and repeated, case folded", values: []string{"Muster.Example.svc, git.example.com", "muster.example.svc,,other.example.com"}, want: []string{"muster.example.svc", "git.example.com", "other.example.com"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			params := map[string][]string{}
			if test.values != nil {
				params[adk.ActorJWTHostsHeader] = test.values
			}
			ctx, _ := a2asrv.NewCallContext(t.Context(), a2asrv.NewServiceParams(params))
			require.Equal(t, test.want, ActorJWTHosts(ctx))
		})
	}
	require.Nil(t, ActorJWTHosts(t.Context()), "a call outside A2A names no host")
}

func TestTakesActorJWT(t *testing.T) {
	hosts := []string{"muster.example.svc"}
	require.True(t, TakesActorJWT("https://Muster.Example.svc:8090/mcp", map[string]string{"X-Muster-Toolset": "all"}, hosts))
	require.False(t, TakesActorJWT("https://muster.example.svc/mcp", map[string]string{"authorization": "Bearer own"}, hosts), "a server that owns its Authorization")
	require.False(t, TakesActorJWT("https://tools.example.svc/mcp", nil, hosts), "another host")
	require.False(t, TakesActorJWT("https://muster.example.svc/mcp", nil, nil), "a turn without actor-JWT hosts")
	require.False(t, TakesActorJWT("://muster.example.svc", nil, hosts), "an unparsable URL")
}

func TestActorJWTHeaders(t *testing.T) {
	hosts := []string{"muster.example.svc"}
	compiled := map[string]string{"X-Muster-Toolset": "all"}
	require.Equal(t, map[string]string{"X-Muster-Toolset": "all", "Authorization": ActorJWTAuthorization}, ActorJWTHeaders("https://muster.example.svc/mcp", compiled, hosts))
	require.Equal(t, map[string]string{"X-Muster-Toolset": "all"}, compiled, "the compiled headers are not changed")
	require.Equal(t, map[string]string{"Authorization": ActorJWTAuthorization}, ActorJWTHeaders("https://muster.example.svc/mcp", nil, hosts))
	owned := map[string]string{"authorization": "${KAGENT_CREDENTIAL}"}
	require.Equal(t, owned, ActorJWTHeaders("https://muster.example.svc/mcp", owned, hosts), "a server that owns its Authorization")
	require.Nil(t, ActorJWTHeaders("https://tools.example.svc/mcp", nil, hosts), "another host")
	require.Equal(t, compiled, ActorJWTHeaders("https://muster.example.svc/mcp", compiled, nil), "a turn without actor-JWT hosts")
}

func TestWithoutUserinfo(t *testing.T) {
	for origin, want := range map[string]string{
		"https://x-access-token:secret@github.com/o/r.git": "https://github.com/o/r.git",
		"https://github.com/o/r.git":                       "https://github.com/o/r.git",
		"/srv/git/o/r.git":                                 "/srv/git/o/r.git",
		"git@github.com:o/r.git":                           "git@github.com:o/r.git",
	} {
		require.Equal(t, want, withoutUserinfo(origin), origin)
	}
}

func TestReportNotice(t *testing.T) {
	require.Empty(t, Report{Fetched: []string{"o/r"}}.Notice())
	notice := Report{Problems: []Problem{{Repository: "o/r", Reason: "the fetch from origin failed: 403"}}}.Notice()
	require.Contains(t, notice, "o/r: the fetch from origin failed: 403")

	// A retry names what it brought up to date, and what failed again as a
	// problem only.
	retried := Report{Retried: []string{"o/r", "o/s"}, Problems: []Problem{{Repository: "o/s", Reason: "not cloned: disk full"}}}.Notice()
	require.Equal(t, "Workspace setup: an earlier turn could not clone or fetch these repositories; they are up to date now: o/r.\n"+
		"Workspace setup: these repositories stay at the workspace's last sync.\n- o/s: not cloned: disk full", retried)
}

// A turn's notice names a failed setup, the directory a returning session
// finds set up again, and the problems, in that order; a first-ever setup and
// a directory set up before say nothing.
func TestReportTurnNotice(t *testing.T) {
	problems := Report{SetUp: true, Problems: []Problem{{Repository: "o/r", Reason: "the fetch from origin failed: 403"}}}
	for _, test := range []struct {
		name      string
		report    Report
		err       error
		returning bool
		want      []string
	}{
		{name: "set up before", report: Report{}, returning: true},
		{name: "first-ever setup", report: Report{SetUp: true}},
		{name: "returning session", report: Report{SetUp: true}, returning: true, want: []string{FreshDirectoryNotice}},
		{
			name: "returning session with a problem", report: problems, err: errors.New("disk full"), returning: true,
			want: []string{"Workspace setup failed: disk full", FreshDirectoryNotice, problems.Notice()},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, strings.Join(test.want, "\n"), test.report.TurnNotice(test.err, test.returning))
		})
	}
}

// forge is a set of origins on the local filesystem and a workspace volume
// with a bare mirror of each.
type forge struct {
	origins, mirrors, directory string
}

func newForge(t *testing.T, repositories ...string) *forge {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	f := &forge{origins: filepath.Join(root, "origins"), mirrors: filepath.Join(root, "mirrors"), directory: filepath.Join(root, "sessions", "s")}
	require.NoError(t, os.MkdirAll(f.directory, 0o755))
	for _, repository := range repositories {
		origin := f.origin(repository)
		gitIn(t, "", "init", "--quiet", "--initial-branch=main", origin)
		f.commit(t, repository, "README.md", "# "+repository+"\n")
		// A file:// URL, as a provider's origin is a URL: a mirror's origin is
		// never a path on the local filesystem.
		gitIn(t, "", "clone", "--quiet", "--mirror", f.originURL(repository), filepath.Join(f.mirrors, repository+".git"))
	}
	return f
}

func (f *forge) origin(repository string) string {
	return filepath.Join(f.origins, filepath.FromSlash(repository))
}

func (f *forge) originURL(repository string) string {
	return "file://" + f.origin(repository)
}

func (f *forge) commit(t *testing.T, repository, name, content string) string {
	t.Helper()
	origin := f.origin(repository)
	require.NoError(t, os.WriteFile(filepath.Join(origin, name), []byte(content), 0o644))
	gitIn(t, origin, "add", ".")
	gitIn(t, origin, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--message", "Change "+name)
	return gitIn(t, origin, "rev-parse", "HEAD")
}

func (f *forge) dispatch(changed ...string) Dispatch {
	return Dispatch{Directory: f.directory, Mirrors: f.mirrors, Changed: changed}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "git", args...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), output)
	return strings.TrimSpace(string(output))
}

// Every mirror gets a clone with alternates and no working tree, whose origin
// is the mirror's; the changed repository alone is fetched; the notes say how
// to check one out, and a switch of the default branch does.
func TestPrepare(t *testing.T) {
	f := newForge(t, "e2e/alpha", "e2e/beta")
	synced := gitIn(t, f.origin("e2e/alpha"), "rev-parse", "HEAD")
	moved := f.commit(t, "e2e/beta", "CHANGED.md", "after the sync\n")
	// An origin that moved but was not named changed is never fetched.
	f.commit(t, "e2e/alpha", "UNNAMED.md", "not named changed\n")

	report, err := Prepare(t.Context(), f.dispatch("e2e/beta"), Options{Notes: "NOTES.md"})
	require.NoError(t, err)
	require.Equal(t, Report{SetUp: true, Cloned: []string{"e2e/alpha", "e2e/beta"}, Fetched: []string{"e2e/beta"}}, report)
	require.Empty(t, report.Notice())

	for _, repository := range []string{"e2e/alpha", "e2e/beta"} {
		clone := filepath.Join(f.directory, repository)
		alternates, err := os.ReadFile(filepath.Join(clone, ".git", "objects", "info", "alternates"))
		require.NoError(t, err)
		require.Equal(t, filepath.Join(f.mirrors, repository+".git", "objects"), strings.TrimSpace(string(alternates)))
		require.Equal(t, f.originURL(repository), gitIn(t, clone, "remote", "get-url", "origin"))
		entries, err := os.ReadDir(clone)
		require.NoError(t, err)
		require.Len(t, entries, 1, "%s has no working tree", repository)
		require.Equal(t, "refs/heads/main", gitIn(t, clone, "symbolic-ref", "HEAD"))
	}
	require.Equal(t, synced, gitIn(t, filepath.Join(f.directory, "e2e/alpha"), "rev-parse", "origin/main"))
	require.Equal(t, moved, gitIn(t, filepath.Join(f.directory, "e2e/beta"), "rev-parse", "origin/main"))

	beta := filepath.Join(f.directory, "e2e/beta")
	gitIn(t, beta, "switch", "--quiet", "main")
	require.FileExists(t, filepath.Join(beta, "CHANGED.md"))
	require.Equal(t, moved, gitIn(t, beta, "rev-parse", "HEAD"))

	notes, err := os.ReadFile(filepath.Join(f.directory, "NOTES.md"))
	require.NoError(t, err)
	require.Contains(t, string(notes), "git switch <default branch>")
	require.Contains(t, string(notes), "`e2e/alpha`")

	var recorded state
	contents, err := os.ReadFile(filepath.Join(f.directory, StateFile))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(contents, &recorded))
	require.Equal(t, []string{"e2e/beta"}, recorded.Fetched)
}

// A setup run as another process answers with the report Prepare gives, and
// with the error of a directory that cannot be set up at all.
func TestPrepareAs(t *testing.T) {
	f := newForge(t, "e2e/alpha", "e2e/beta")
	moved := f.commit(t, "e2e/beta", "CHANGED.md", "after the sync\n")
	environment := append(os.Environ(), prepareRequestedEnv+"=1")

	report, err := PrepareAs(t.Context(), f.dispatch("e2e/beta"), Options{Notes: "NOTES.md", Environment: environment}, nil, os.Args[0])
	require.NoError(t, err)
	require.Equal(t, Report{SetUp: true, Cloned: []string{"e2e/alpha", "e2e/beta"}, Fetched: []string{"e2e/beta"}}, report)
	require.Equal(t, moved, gitIn(t, filepath.Join(f.directory, "e2e/beta"), "rev-parse", "origin/main"))
	require.FileExists(t, filepath.Join(f.directory, "NOTES.md"))
	require.FileExists(t, filepath.Join(f.directory, StateFile))

	_, err = PrepareAs(t.Context(), Dispatch{Directory: "relative", Mirrors: f.mirrors}, Options{Environment: environment}, nil, os.Args[0])
	require.ErrorContains(t, err, "absolute paths")
	_, err = PrepareAs(t.Context(), f.dispatch(), Options{Environment: environment}, nil)
	require.ErrorContains(t, err, "command")
}

// A directory set up once is left alone: a later turn neither clones nor
// fetches again.
func TestPrepareOnce(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	first, err := Prepare(t.Context(), f.dispatch(), Options{})
	require.NoError(t, err)
	require.True(t, first.SetUp)
	f.commit(t, "e2e/alpha", "LATER.md", "later\n")
	second, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{})
	require.NoError(t, err)
	require.Equal(t, Report{}, second)
	require.NotEqual(t, gitIn(t, f.origin("e2e/alpha"), "rev-parse", "HEAD"),
		gitIn(t, filepath.Join(f.directory, "e2e/alpha"), "rev-parse", "origin/main"))
}

// A fetch that failed is retried by the next turn, which says so; once it
// succeeds, the directory is left alone.
func TestPrepareRetriesAFailedFetch(t *testing.T) {
	f := newForge(t, "e2e/alpha", "e2e/beta")
	moved := f.commit(t, "e2e/beta", "CHANGED.md", "after the sync\n")
	aside := f.origin("e2e/beta") + ".aside"
	require.NoError(t, os.Rename(f.origin("e2e/beta"), aside))
	first, err := Prepare(t.Context(), f.dispatch("e2e/beta"), Options{})
	require.NoError(t, err)
	require.Empty(t, first.Fetched)
	require.Len(t, first.Problems, 1)
	require.Equal(t, "e2e/beta", first.Problems[0].Repository)

	// Still failing: the next turn tries again and the problem stays.
	again, err := Prepare(t.Context(), f.dispatch("e2e/beta"), Options{})
	require.NoError(t, err)
	require.Equal(t, []string{"e2e/beta"}, again.Retried)
	require.Len(t, again.Problems, 1)
	require.False(t, again.SetUp)

	require.NoError(t, os.Rename(aside, f.origin("e2e/beta")))
	retried, err := Prepare(t.Context(), f.dispatch("e2e/beta"), Options{})
	require.NoError(t, err)
	require.Equal(t, Report{Fetched: []string{"e2e/beta"}, Retried: []string{"e2e/beta"}}, retried)
	require.Contains(t, retried.TurnNotice(nil, true), "they are up to date now: e2e/beta.")
	require.NotContains(t, retried.TurnNotice(nil, true), FreshDirectoryNotice, "a retry is no fresh directory")
	require.Equal(t, moved, gitIn(t, filepath.Join(f.directory, "e2e/beta"), "rev-parse", "origin/main"))
	recorded := readTestState(t, f.directory)
	require.Equal(t, []string{"e2e/alpha", "e2e/beta"}, recorded.Cloned)
	require.Equal(t, []string{"e2e/beta"}, recorded.Fetched)
	require.Empty(t, recorded.Problems)

	settled, err := Prepare(t.Context(), f.dispatch("e2e/beta"), Options{})
	require.NoError(t, err)
	require.Equal(t, Report{}, settled)
}

// A clone that failed is cloned by the next turn, fetched when it is changed,
// and joins the notes and glab's configuration.
func TestPrepareRetriesAFailedClone(t *testing.T) {
	f := newForge(t, "e2e/alpha", "g/p")
	gitIn(t, filepath.Join(f.mirrors, "g/p.git"), "remote", "set-url", "origin", "https://gitlab.example.com/g/p.git")
	moved := f.commit(t, "e2e/alpha", "CHANGED.md", "after the sync\n")
	// A file where the clone goes fails the clone.
	require.NoError(t, os.MkdirAll(filepath.Join(f.directory, "e2e"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(f.directory, "e2e/alpha"), []byte("in the way"), 0o644))
	first, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Notes: "NOTES.md"})
	require.NoError(t, err)
	require.Equal(t, []string{"g/p"}, first.Cloned)
	require.Len(t, first.Problems, 1)
	require.Equal(t, "e2e/alpha", first.Problems[0].Repository)
	require.Contains(t, first.Problems[0].Reason, "not cloned")

	require.NoError(t, os.Remove(filepath.Join(f.directory, "e2e/alpha")))
	// The changed repositories are the dispatch's, as on every turn.
	retried, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Notes: "NOTES.md"})
	require.NoError(t, err)
	require.Equal(t, Report{Cloned: []string{"e2e/alpha"}, Fetched: []string{"e2e/alpha"}, Retried: []string{"e2e/alpha"}}, retried)
	// The local origin of e2e/alpha is a path: fetched over file://.
	require.Equal(t, moved, gitIn(t, filepath.Join(f.directory, "e2e/alpha"), "rev-parse", "origin/main"))
	notes, err := os.ReadFile(filepath.Join(f.directory, "NOTES.md"))
	require.NoError(t, err)
	require.Contains(t, string(notes), "`e2e/alpha`")
	require.Contains(t, string(notes), "`g/p`")
	recorded := readTestState(t, f.directory)
	require.Equal(t, []string{"g/p", "e2e/alpha"}, recorded.Cloned)
	require.Empty(t, recorded.Problems)
}

// The state a setup recorded before retries existed is the same file: its
// problems are retried by the next turn.
func TestPrepareRetriesAnEarlierState(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	_, err := Prepare(t.Context(), f.dispatch(), Options{})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(f.directory, StateFile), []byte(`{"setUp":"2026-10-01T00:00:00Z","cloned":["e2e/alpha"],`+
		`"problems":[{"repository":"e2e/alpha","reason":"the fetch from origin failed: fatal: unable to access"}]}`), 0o644))
	moved := f.commit(t, "e2e/alpha", "LATER.md", "later\n")
	report, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{})
	require.NoError(t, err)
	require.Equal(t, Report{Fetched: []string{"e2e/alpha"}, Retried: []string{"e2e/alpha"}}, report)
	require.Equal(t, moved, gitIn(t, filepath.Join(f.directory, "e2e/alpha"), "rev-parse", "origin/main"))
	recorded := readTestState(t, f.directory)
	require.Equal(t, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), recorded.SetUp, "a retry keeps when the directory was set up")
	require.Empty(t, recorded.Problems)
}

// What no retry can fix, a changed repository without a mirror or a changed
// entry that names no <owner>/<repository>, is reported once and not retried.
func TestPrepareDoesNotRetryWithoutAMirror(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	dispatch := f.dispatch("e2e/gone")
	dispatch.Ignored = []string{"group/subgroup/api"}
	first, err := Prepare(t.Context(), dispatch, Options{})
	require.NoError(t, err)
	require.Equal(t, []Problem{
		{Repository: "group/subgroup/api", Reason: "not fetched: it names no <owner>/<repository>"},
		{Repository: "e2e/gone", Reason: "not fetched: the workspace has no mirror of it"},
	}, first.Problems)
	require.Contains(t, first.Notice(), "- group/subgroup/api: not fetched: it names no <owner>/<repository>")

	second, err := Prepare(t.Context(), dispatch, Options{})
	require.NoError(t, err)
	require.Equal(t, Report{}, second)
	require.Len(t, readTestState(t, f.directory).Problems, 2, "the state keeps what was never set up")
}

// A state the agent overwrote with something else records a setup with
// nothing to retry, as any state did before retries.
func TestPrepareWithAnUnreadableState(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	require.NoError(t, os.MkdirAll(filepath.Join(f.directory, filepath.Dir(StateFile)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(f.directory, StateFile), []byte("not json"), 0o644))
	report, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{})
	require.NoError(t, err)
	require.Equal(t, Report{}, report)
	require.NoDirExists(t, filepath.Join(f.directory, "e2e/alpha"))
}

func readTestState(t *testing.T, directory string) state {
	t.Helper()
	var recorded state
	contents, err := os.ReadFile(filepath.Join(directory, StateFile))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(contents, &recorded))
	return recorded
}

// A fetch the origin refuses, and a changed repository without a mirror, are
// problems of the report; the rest of the directory is set up.
func TestPrepareReportsARefusedFetch(t *testing.T) {
	f := newForge(t, "e2e/alpha", "e2e/beta")
	require.NoError(t, os.RemoveAll(f.origin("e2e/beta")))
	report, err := Prepare(t.Context(), f.dispatch("e2e/beta", "e2e/gone"), Options{})
	require.NoError(t, err)
	require.Equal(t, []string{"e2e/alpha", "e2e/beta"}, report.Cloned)
	require.Empty(t, report.Fetched)
	require.Len(t, report.Problems, 2)
	require.Equal(t, "e2e/beta", report.Problems[0].Repository)
	require.Contains(t, report.Problems[0].Reason, "the fetch from origin failed")
	require.Equal(t, Problem{Repository: "e2e/gone", Reason: "not fetched: the workspace has no mirror of it"}, report.Problems[1])
	require.Contains(t, report.Notice(), "e2e/beta: the fetch from origin failed")
}

// unreadableMirrorConfig is what git prints when the mirror's config cannot
// be read, as when the workspace's sync replaces it mid-read.
const unreadableMirrorConfig = "warning: unable to access './config': Permission denied\nfatal: unable to access 'config': Permission denied"

// failOriginReads puts a git on PATH that fails the next failures reads of a
// mirror's origin as an unreadable config does, and logs every command it
// runs to the returned file. Root reads any file, so the failure is
// simulated rather than made with a mode.
func failOriginReads(t *testing.T, failures int) string {
	t.Helper()
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	bin := t.TempDir()
	log, counter, stderr := filepath.Join(bin, "log"), filepath.Join(bin, "failures"), filepath.Join(bin, "stderr")
	require.NoError(t, os.WriteFile(counter, []byte(strconv.Itoa(failures)), 0o644))
	require.NoError(t, os.WriteFile(stderr, []byte(unreadableMirrorConfig+"\n"), 0o644))
	script := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> %[1]q
case "$*" in *"config --get remote.origin.url"*)
	left=$(cat %[2]q)
	if [ "$left" -gt 0 ]; then
		echo $((left - 1)) > %[2]q
		cat %[3]q >&2
		exit 128
	fi;;
esac
exec %[4]q "$@"
`, log, counter, stderr, real)
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// A mirror's origin that cannot be read is a problem naming the cause: the
// clone stands without an origin, never with the mirror's path, and is not
// fetched, from the mirror or anywhere, until a later turn reads it.
func TestPrepareReportsAnUnreadableMirrorOrigin(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	f.commit(t, "e2e/alpha", "CHANGED.md", "after the sync\n")
	log := failOriginReads(t, originReadAttempts)
	report, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Equal(t, []string{"e2e/alpha"}, report.Cloned)
	require.Empty(t, report.Fetched)
	require.Equal(t, []Problem{{Repository: "e2e/alpha", Reason: "origin unknown: fatal: unable to access 'config': Permission denied"}}, report.Problems)
	commands, err := os.ReadFile(log)
	require.NoError(t, err)
	require.NotContains(t, string(commands), "fetch", "nothing is fetched")
	require.Equal(t, originReadAttempts, strings.Count(string(commands), "config --get remote.origin.url"), "a failed read is tried again")
	command := exec.CommandContext(t.Context(), "git", "config", "--get", "remote.origin.url")
	command.Dir = filepath.Join(f.directory, "e2e/alpha")
	require.Error(t, command.Run(), "the clone keeps no origin")

	// The next turn reads the origin again, sets it on the clone in place and
	// fetches the changed repository.
	moved := gitIn(t, f.origin("e2e/alpha"), "rev-parse", "HEAD")
	retried, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Equal(t, Report{Fetched: []string{"e2e/alpha"}, Retried: []string{"e2e/alpha"}}, retried)
	clone := filepath.Join(f.directory, "e2e/alpha")
	require.Equal(t, f.originURL("e2e/alpha"), gitIn(t, clone, "remote", "get-url", "origin"))
	require.Equal(t, moved, gitIn(t, clone, "rev-parse", "origin/main"))
	require.Empty(t, readTestState(t, f.directory).Problems)
}

// A read of the mirror's origin that fails once, then succeeds, gives the
// clone the mirror's origin and fetches it.
func TestPrepareRetriesAMirrorOriginRead(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	moved := f.commit(t, "e2e/alpha", "CHANGED.md", "after the sync\n")
	failOriginReads(t, 1)
	report, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Equal(t, Report{SetUp: true, Cloned: []string{"e2e/alpha"}, Fetched: []string{"e2e/alpha"}}, report)
	clone := filepath.Join(f.directory, "e2e/alpha")
	require.Equal(t, f.originURL("e2e/alpha"), gitIn(t, clone, "remote", "get-url", "origin"))
	require.Equal(t, moved, gitIn(t, clone, "rev-parse", "origin/main"))
}

// movedMirrorObject is what git prints when the workspace's sync repacks the
// mirror on a network volume while a clone reads it.
const movedMirrorObject = "error: unable to open loose object 053ecb22aa9a3a1b6c0b1e8c5e0f7d2c9f1b4a67: Stale file handle\nfatal: update_ref failed for ref 'HEAD': cannot update ref 'refs/heads/main': trying to write ref 'refs/heads/main' with nonexistent object 053ecb22aa9a3a1b6c0b1e8c5e0f7d2c9f1b4a67"

// failClones puts a git on PATH that fails the next failures clones with
// stderr, leaving the clone's .git behind as a clone whose cleanup failed
// does, and logs every command it runs, with the locale it runs in, to the
// returned file. With lockCloneEnv set it also makes the clone's directory
// read-only, so the partial clone cannot be removed. It shortens the wait
// between clone attempts.
func failClones(t *testing.T, failures int, stderr string) string {
	t.Helper()
	backoff := cloneBackoff
	cloneBackoff = time.Millisecond
	t.Cleanup(func() { cloneBackoff = backoff })
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	bin := t.TempDir()
	log, counter, output := filepath.Join(bin, "log"), filepath.Join(bin, "failures"), filepath.Join(bin, "stderr")
	require.NoError(t, os.WriteFile(counter, []byte(strconv.Itoa(failures)), 0o644))
	require.NoError(t, os.WriteFile(output, []byte(stderr+"\n"), 0o644))
	script := fmt.Sprintf(`#!/bin/sh
printf '%%s [LC_ALL=%%s LANGUAGE=%%s]\n' "$*" "$LC_ALL" "$LANGUAGE" >> %[1]q
case "$*" in *" clone "*)
	left=$(cat %[2]q)
	if [ "$left" -gt 0 ]; then
		echo $((left - 1)) > %[2]q
		for clone; do :; done
		mkdir -p "$clone/.git"
		if [ -n "$%[5]s" ]; then chmod a-w "$clone"; fi
		cat %[3]q >&2
		exit 128
	fi;;
esac
exec %[4]q "$@"
`, log, counter, output, real, lockCloneEnv)
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// lockCloneEnv makes the git of failClones leave a partial clone that cannot
// be removed.
const lockCloneEnv = "WORKSPACE_TEST_LOCK_CLONE"

// A partial clone that cannot be removed is a problem naming both causes, and
// is not cloned into again.
func TestPrepareReportsAPartialCloneItCannotRemove(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes a read-only directory's entries")
	}
	f := newForge(t, "e2e/alpha")
	log := failClones(t, cloneAttempts, movedMirrorObject)
	t.Setenv(lockCloneEnv, "1")
	staging := filepath.Join(f.directory, "e2e/.alpha"+stagingSuffix)
	t.Cleanup(func() { _ = os.Chmod(staging, 0o755) })
	report, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Empty(t, report.Cloned)
	require.Len(t, report.Problems, 1)
	require.True(t, strings.HasPrefix(report.Problems[0].Reason, "not cloned: error: unable to open loose object "), report.Problems[0].Reason)
	require.Contains(t, report.Problems[0].Reason, "; remove the partial clone: ")
	require.Equal(t, 1, clones(t, log))
	require.NoDirExists(t, filepath.Join(f.directory, "e2e/alpha"), "the partial clone never takes the repository's place")
}

// The setup's git prints its messages untranslated, whatever locale the
// environment names, so a moved object is recognised in any locale.
func TestPrepareRunsGitInTheCLocale(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	log := failClones(t, 1, movedMirrorObject)
	environment := append(os.Environ(), "LC_ALL=de_DE.UTF-8", "LANGUAGE=de", "LC_MESSAGES=de_DE.UTF-8")
	report, err := Prepare(t.Context(), f.dispatch(), Options{Environment: environment})
	require.NoError(t, err)
	require.Equal(t, []string{"e2e/alpha"}, report.Cloned)
	commands, err := os.ReadFile(log)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(commands)), "\n")
	require.NotEmpty(t, lines)
	for _, line := range lines {
		require.True(t, strings.HasSuffix(line, " [LC_ALL=C LANGUAGE=]"), line)
	}
}

// clones counts the clones the git of failClones ran.
func clones(t *testing.T, log string) int {
	t.Helper()
	commands, err := os.ReadFile(log)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	require.NoError(t, err)
	return strings.Count(string(commands), " clone ")
}

// A clone whose mirror's objects move under it is removed and cloned again
// within the same setup.
func TestPrepareRetriesACloneWhoseMirrorObjectsMoved(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	moved := f.commit(t, "e2e/alpha", "CHANGED.md", "after the sync\n")
	log := failClones(t, 1, movedMirrorObject)
	report, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Equal(t, Report{SetUp: true, Cloned: []string{"e2e/alpha"}, Fetched: []string{"e2e/alpha"}}, report)
	require.Equal(t, 2, clones(t, log))
	clone := filepath.Join(f.directory, "e2e/alpha")
	require.Equal(t, f.originURL("e2e/alpha"), gitIn(t, clone, "remote", "get-url", "origin"))
	require.Equal(t, moved, gitIn(t, clone, "rev-parse", "origin/main"))
}

// A clone whose mirror's objects keep moving is a problem after the bounded
// attempts, leaves no partial clone, and is cloned on the next turn.
func TestPrepareReportsACloneWhoseMirrorObjectsKeepMoving(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	log := failClones(t, cloneAttempts, movedMirrorObject)
	report, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Empty(t, report.Cloned)
	require.Equal(t, []Problem{{Repository: "e2e/alpha", Reason: "not cloned: error: unable to open loose object 053ecb22aa9a3a1b6c0b1e8c5e0f7d2c9f1b4a67: Stale file handle; fatal: update_ref failed for ref 'HEAD': cannot update ref 'refs/heads/main': trying to write ref 'refs/heads/main' with nonexistent object 053ecb22aa9a3a1b6c0b1e8c5e0f7d2c9f1b4a67"}}, report.Problems)
	require.Equal(t, cloneAttempts, clones(t, log))
	require.NoDirExists(t, filepath.Join(f.directory, "e2e/alpha"), "no partial clone passes for a finished one")

	retried, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Equal(t, Report{Cloned: []string{"e2e/alpha"}, Retried: []string{"e2e/alpha"}}, retried)
	require.Empty(t, readTestState(t, f.directory).Problems)
}

// failInClone puts a git on PATH that fails the next failures commands run
// in a clone whose arguments contain command. With lockCloneEnv set it also
// makes the clone's directory read-only, so the clone cannot be removed.
func failInClone(t *testing.T, command string, failures int) {
	t.Helper()
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	bin := t.TempDir()
	counter := filepath.Join(bin, "failures")
	require.NoError(t, os.WriteFile(counter, []byte(strconv.Itoa(failures)), 0o644))
	script := fmt.Sprintf(`#!/bin/sh
case "$*" in *%[1]q*)
	left=$(cat %[2]q)
	if [ "$left" -gt 0 ]; then
		echo $((left - 1)) > %[2]q
		if [ -n "$%[4]s" ]; then chmod a-w "$PWD"; fi
		echo "fatal: cannot lock ref 'refs/heads/main'" >&2
		exit 128
	fi;;
esac
exec %[3]q "$@"
`, command, counter, real, lockCloneEnv)
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// A clone whose local branch could not be removed is a problem and leaves no
// clone, so the next turn clones again and the default branch starts from
// origin.
func TestPrepareRemovesACloneThatKeepsItsLocalBranch(t *testing.T) {
	for _, command := range []string{"symbolic-ref --quiet HEAD", "update-ref -d "} {
		t.Run(command, func(t *testing.T) {
			f := newForge(t, "e2e/alpha")
			failInClone(t, command, 1)
			report, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
			require.NoError(t, err)
			require.Empty(t, report.Cloned)
			require.Equal(t, []Problem{{Repository: "e2e/alpha", Reason: "not cloned: fatal: cannot lock ref 'refs/heads/main'"}}, report.Problems)
			clone := filepath.Join(f.directory, "e2e/alpha")
			require.NoDirExists(t, clone, "no clone with its local branch passes for a finished one")
			require.NoDirExists(t, filepath.Join(f.directory, "e2e/.alpha"+stagingSuffix))

			moved := f.commit(t, "e2e/alpha", "CHANGED.md", "after the first turn\n")
			retried, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Environment: os.Environ()})
			require.NoError(t, err)
			require.Equal(t, Report{Cloned: []string{"e2e/alpha"}, Fetched: []string{"e2e/alpha"}, Retried: []string{"e2e/alpha"}}, retried)
			requireNoLocalBranch(t, clone)
			gitIn(t, clone, "switch", "--quiet", "main")
			require.Equal(t, moved, gitIn(t, clone, "rev-parse", "HEAD"))
		})
	}
}

// requireNoLocalBranch fails unless clone has no local default branch.
func requireNoLocalBranch(t *testing.T, clone string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), "git", "rev-parse", "--verify", "--quiet", "refs/heads/main")
	command.Dir = clone
	require.Error(t, command.Run(), "the clone has no local default branch")
}

// A clone that keeps its local branch and cannot be removed either is a
// problem naming both causes, and is never taken for a finished clone: the
// next turn clones again once the unfinished clone can be removed.
func TestPrepareReportsACloneThatKeepsItsLocalBranchAndCannotBeRemoved(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes a read-only directory's entries")
	}
	f := newForge(t, "e2e/alpha")
	failInClone(t, "update-ref -d ", 1)
	t.Setenv(lockCloneEnv, "1")
	staging := filepath.Join(f.directory, "e2e/.alpha"+stagingSuffix)
	t.Cleanup(func() { _ = os.Chmod(staging, 0o755) })
	report, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Empty(t, report.Cloned)
	require.Len(t, report.Problems, 1)
	require.True(t, strings.HasPrefix(report.Problems[0].Reason, "not cloned: fatal: cannot lock ref 'refs/heads/main'; remove the unfinished clone: "), report.Problems[0].Reason)
	clone := filepath.Join(f.directory, "e2e/alpha")
	require.NoDirExists(t, clone, "the unfinished clone never takes the repository's place")

	retried, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Empty(t, retried.Cloned)
	require.Len(t, retried.Problems, 1)
	require.Contains(t, retried.Problems[0].Reason, "remove an earlier unfinished clone: ")
	require.NoDirExists(t, clone)

	require.NoError(t, os.Chmod(staging, 0o755))
	recovered, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Equal(t, Report{Cloned: []string{"e2e/alpha"}, Retried: []string{"e2e/alpha"}}, recovered)
	requireNoLocalBranch(t, clone)
	require.NoDirExists(t, staging)
}

// A setup stopped between the clone and the removal of its local branch
// records nothing and leaves only the unfinished clone, which the next setup
// removes before it clones.
func TestPrepareRemovesTheCloneOfAStoppedSetup(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	staging := filepath.Join(f.directory, "e2e/.alpha"+stagingSuffix)
	require.NoError(t, os.MkdirAll(filepath.Dir(staging), 0o755))
	gitIn(t, filepath.Dir(staging), "clone", "--quiet", "--shared", "--no-checkout", filepath.Join(f.mirrors, "e2e/alpha.git"), staging)

	moved := f.commit(t, "e2e/alpha", "CHANGED.md", "after the stopped setup\n")
	report, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Equal(t, Report{SetUp: true, Cloned: []string{"e2e/alpha"}, Fetched: []string{"e2e/alpha"}}, report)
	require.NoDirExists(t, staging)
	clone := filepath.Join(f.directory, "e2e/alpha")
	requireNoLocalBranch(t, clone)
	gitIn(t, clone, "switch", "--quiet", "main")
	require.Equal(t, moved, gitIn(t, clone, "rev-parse", "HEAD"))
}

// A clone that fails for any other reason is a problem at once.
func TestPrepareDoesNotRetryACloneThatFailsOtherwise(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	log := failClones(t, 1, "fatal: '/mirrors/e2e/alpha.git' does not appear to be a git repository")
	report, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Empty(t, report.Cloned)
	require.Equal(t, []Problem{{Repository: "e2e/alpha", Reason: "not cloned: fatal: '/mirrors/e2e/alpha.git' does not appear to be a git repository"}}, report.Problems)
	require.Equal(t, 1, clones(t, log))
	require.NoDirExists(t, filepath.Join(f.directory, "e2e/alpha"), "no partial clone passes for a finished one")
}

// A directory that holds anything where a clone goes is the agent's: nothing
// is cloned over it, and it is never removed.
func TestPrepareNeverRemovesTheAgentsDirectory(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	work := filepath.Join(f.directory, "e2e/alpha/WORK.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(work), 0o755))
	require.NoError(t, os.WriteFile(work, []byte("the agent's\n"), 0o644))
	log := failClones(t, cloneAttempts, movedMirrorObject)
	report, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Empty(t, report.Cloned)
	require.Equal(t, []Problem{{Repository: "e2e/alpha", Reason: "not cloned: e2e/alpha already exists and is not an empty directory"}}, report.Problems)
	require.Equal(t, 0, clones(t, log))
	require.FileExists(t, work)
}

// A clone whose .git cannot be looked at for any reason but its absence is a
// problem, and nothing is cloned over what is there.
func TestPrepareDoesNotCloneOverWhatItCannotLookAt(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	file := filepath.Join(f.directory, "e2e/alpha")
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte("the agent's\n"), 0o644))
	log := failClones(t, 0, "")
	report, err := Prepare(t.Context(), f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Empty(t, report.Cloned)
	require.Len(t, report.Problems, 1)
	require.True(t, strings.HasPrefix(report.Problems[0].Reason, "not cloned: "), report.Problems[0].Reason)
	require.Contains(t, report.Problems[0].Reason, "not a directory")
	require.Equal(t, 0, clones(t, log))
	require.FileExists(t, file)
}

// A setup cancelled while it waits to clone again reports the clone's cause
// and the cancellation.
func TestPrepareReportsACloneCancelledBetweenAttempts(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	log := failClones(t, cloneAttempts, movedMirrorObject)
	cloneBackoff = time.Minute
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	report, err := Prepare(ctx, f.dispatch(), Options{Environment: os.Environ()})
	require.NoError(t, err)
	require.Len(t, report.Problems, 1)
	require.Contains(t, report.Problems[0].Reason, "Stale file handle")
	require.True(t, strings.HasSuffix(report.Problems[0].Reason, "; cancelled before attempt 2 of 3: context deadline exceeded"), report.Problems[0].Reason)
	require.Equal(t, 1, clones(t, log))
	require.NoDirExists(t, filepath.Join(f.directory, "e2e/alpha"))
}

func TestMirrorObjectMoved(t *testing.T) {
	for output, want := range map[string]bool{
		movedMirrorObject: true,
		"error: unable to open loose object 053ecb22: No such file or directory":                true,
		"fatal: unable to read 053ecb22: Stale NFS file handle":                                 true,
		"error: packfile /mirrors/e2e/alpha.git/objects/pack/pack-1a2b.pack cannot be accessed": true,
		"error: packfile /mirrors/e2e/alpha.git/objects/pack/pack-1a2b.pack index unavailable":  true,
		"fatal: '/mirrors/e2e/alpha.git' does not appear to be a git repository":                false,
		"fatal: detected dubious ownership in repository at '/mirrors/e2e/alpha.git'":           false,
		"fatal: could not create work tree dir 'e2e/alpha': Permission denied":                  false,
		"warning: remote HEAD refers to nonexistent ref, unable to checkout":                    false,
		"fatal: destination path 'e2e/alpha' already exists and is not an empty directory":      false,
	} {
		require.Equal(t, want, mirrorObjectMoved(&gitError{output: output}), output)
	}
	require.False(t, mirrorObjectMoved(errors.New("Stale file handle")), "not a git command's failure")
}

// A mirror without an origin stays the clone's origin, and a changed
// repository behind it is not fetched: a fetch from the mirror moves nothing.
func TestPrepareWithAMirrorWithoutOrigin(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	mirror := filepath.Join(f.mirrors, "e2e/alpha.git")
	gitIn(t, mirror, "remote", "remove", "origin")
	report, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{})
	require.NoError(t, err)
	require.Equal(t, []string{"e2e/alpha"}, report.Cloned)
	require.Empty(t, report.Fetched)
	require.Equal(t, []Problem{{Repository: "e2e/alpha", Reason: "not fetched: no provider origin"}}, report.Problems)
	require.Equal(t, mirror, gitIn(t, filepath.Join(f.directory, "e2e/alpha"), "remote", "get-url", "origin"))
}

func TestProviderOrigin(t *testing.T) {
	for origin, want := range map[string]bool{
		"https://github.com/o/r.git": true,
		"git@github.com:o/r.git":     true,
		"ssh://git@host/o/r.git":     true,
		"file:///srv/git/o/r.git":    true,
		"/mirrors/o/r.git":           false,
		"../o/r.git":                 false,
		"./a:b":                      false,
		"":                           false,
	} {
		require.Equal(t, want, providerOrigin(origin), origin)
	}
}

// A reason keeps the first fatal: or error: line, which names the cause,
// beside the last.
func TestReason(t *testing.T) {
	exit := errors.New("exit status 128")
	for _, test := range []struct{ name, stderr, want string }{
		{name: "no output", want: "exit status 128"},
		{name: "one line", stderr: "fatal: repository not found\n", want: "fatal: repository not found"},
		{
			name:   "the cause before where git stopped",
			stderr: unreadableMirrorConfig + "\nfatal: expected flush after capabilities\n",
			want:   "fatal: unable to access 'config': Permission denied; fatal: expected flush after capabilities",
		},
		{name: "no fatal line", stderr: "warning: one\nhint: two", want: "hint: two"},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, reason(test.stderr, exit))
		})
	}
	require.Len(t, reason("fatal: "+strings.Repeat("x", 2*maxReasonBytes), exit), maxReasonBytes)
}

// A fetch beyond its timeout is a problem, not a hung turn.
func TestPrepareBoundsAFetch(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	// An origin that never answers: a fetch over ext:: from a command that
	// sleeps.
	clone := filepath.Join(f.mirrors, "e2e/alpha.git")
	gitIn(t, clone, "config", "remote.origin.url", "ext::sleep 30")
	t.Setenv("GIT_ALLOW_PROTOCOL", "ext:file")
	started := time.Now()
	report, err := Prepare(t.Context(), f.dispatch("e2e/alpha"), Options{Environment: os.Environ(), FetchTimeout: 200 * time.Millisecond})
	require.NoError(t, err)
	require.Less(t, time.Since(started), 20*time.Second)
	require.Len(t, report.Problems, 1)
	require.Contains(t, report.Problems[0].Reason, "timed out")
}

// A link the agent left in its directory never takes a write of the setup
// outside it.
func TestPrepareStaysInTheDirectory(t *testing.T) {
	f := newForge(t, "e2e/alpha")
	outside := filepath.Join(t.TempDir(), "outside")
	require.NoError(t, os.WriteFile(outside, []byte("untouched"), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(f.directory, "NOTES.md")))
	require.NoError(t, os.Symlink(filepath.Dir(outside), filepath.Join(f.directory, ".kagent")))
	_, err := Prepare(t.Context(), f.dispatch(), Options{Notes: "NOTES.md"})
	require.Error(t, err)
	contents, err := os.ReadFile(outside)
	require.NoError(t, err)
	require.Equal(t, "untouched", string(contents))
	_, err = os.Stat(filepath.Join(filepath.Dir(outside), "workspace.json"))
	require.True(t, errors.Is(err, os.ErrNotExist), "the state was written outside the directory")
}

// A dispatch without mirrors has nothing to set up, and writes nothing.
func TestPrepareWithoutMirrors(t *testing.T) {
	directory := t.TempDir()
	report, err := Prepare(t.Context(), Dispatch{Directory: directory, Changed: []string{"o/r"}}, Options{Notes: "NOTES.md"})
	require.NoError(t, err)
	require.Equal(t, Report{}, report)
	entries, err := os.ReadDir(directory)
	require.NoError(t, err)
	require.Empty(t, entries)
	_, err = os.Stat(filepath.Join(directory, StateFile))
	require.True(t, errors.Is(err, os.ErrNotExist))
}

// The agent's own git clones a mirror that belongs to another user once its
// environment trusts the mirrors, and still refuses another user's
// repository outside them; a dispatch without mirrors trusts nothing.
func TestTrustMirrors(t *testing.T) {
	require.Equal(t, []string{"A=1"}, TrustMirrors(Dispatch{Directory: "/workspace"}, []string{"A=1"}))
	require.Equal(t, []string{"A=1", "GIT_CONFIG_KEY_0=x.y", "GIT_CONFIG_VALUE_0=z",
		"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_1=safe.directory", "GIT_CONFIG_VALUE_1=/mirrors/*"},
		TrustMirrors(Dispatch{Mirrors: "/mirrors"}, []string{"A=1", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=x.y", "GIT_CONFIG_VALUE_0=z"}),
		"an entry already configured stays")

	f := newForge(t, "o/r")
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.git")
	gitIn(t, "", "clone", "--quiet", "--bare", f.origin("o/r"), elsewhere)
	// git's own switch for a repository that belongs to another user, and
	// its messages untranslated.
	environment := append(os.Environ(), "GIT_TEST_ASSUME_DIFFERENT_OWNER=1", "LC_ALL=C")
	clone := func(environment []string, source string) error {
		command := exec.CommandContext(t.Context(), "git", "clone", "--quiet", source, filepath.Join(t.TempDir(), "clone"))
		command.Env = environment
		output, err := command.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, output)
		}
		return nil
	}
	mirror := filepath.Join(f.mirrors, "o", "r.git")
	require.ErrorContains(t, clone(environment, mirror), "dubious ownership", "an untrusted mirror")
	trusted := TrustMirrors(f.dispatch(), environment)
	require.NoError(t, clone(trusted, mirror))
	require.ErrorContains(t, clone(trusted, elsewhere), "dubious ownership", "a repository outside the mirrors")
}

func TestMirrors(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"o/b.git", "o/a.git", "p/c.git", "o/not-a-mirror", ".hidden/x.git"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, path), 0o755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "o", "file.git"), nil, 0o644))
	repositories, err := Mirrors(dir)
	require.NoError(t, err)
	require.Equal(t, []string{"o/a", "o/b", "p/c"}, repositories)
}

// A workspace turn's git answers a host's challenge with the placeholder, so
// the egress gateway has an Authorization header to replace, gh gets its
// placeholder token and, in a workspace, glab sends it as an OAuth2 bearer; an
// own GH_TOKEN or glab token stands, a directory without a workspace gets no
// glab placeholder, and a turn without a working directory gets none.
func TestAsThePerson(t *testing.T) {
	person := func(values ...string) context.Context {
		ctx, _ := a2asrv.NewCallContext(t.Context(), a2asrv.NewServiceParams(map[string][]string{adk.UserHeader: values}))
		return ctx
	}
	configured := []string{"PATH=/bin", "GIT_AUTHOR_NAME=sandbox", "GIT_COMMITTER_EMAIL=sandbox@localhost", "GIT_CONFIG_COUNT=1"}
	for _, test := range []struct {
		name string
		ctx  context.Context
		want []string
	}{
		{
			name: "the person of the turn is author and committer",
			ctx:  person(" person@example.com "),
			want: []string{
				"PATH=/bin", "GIT_CONFIG_COUNT=1",
				"GIT_AUTHOR_NAME=person@example.com", "GIT_AUTHOR_EMAIL=person@example.com",
				"GIT_COMMITTER_NAME=person@example.com", "GIT_COMMITTER_EMAIL=person@example.com",
			},
		},
		{name: "a turn without a person gets no identity", ctx: person(""), want: []string{"PATH=/bin", "GIT_CONFIG_COUNT=1"}},
		{name: "a call without the header gets no identity", ctx: person(), want: []string{"PATH=/bin", "GIT_CONFIG_COUNT=1"}},
		{name: "no A2A call gets no identity", ctx: t.Context(), want: []string{"PATH=/bin", "GIT_CONFIG_COUNT=1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := AsThePerson(test.ctx, configured); !slices.Equal(got, test.want) {
				t.Fatalf("AsThePerson() = %q, want %q", got, test.want)
			}
			if want := []string{"PATH=/bin", "GIT_AUTHOR_NAME=sandbox", "GIT_COMMITTER_EMAIL=sandbox@localhost", "GIT_CONFIG_COUNT=1"}; !slices.Equal(configured, want) {
				t.Fatalf("input environment mutated to %q", configured)
			}
		})
	}
}
