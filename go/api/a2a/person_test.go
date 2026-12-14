package a2a

import (
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/stretchr/testify/require"
)

func TestPersonOfTurn(t *testing.T) {
	scenarios := []struct {
		name   string
		params map[string][]string
		want   string
	}{
		{
			name:   "Given a turn its owner sent, when the person is read, assert that it is the owner",
			params: map[string][]string{UserIDHeader: {"owner@example.com"}},
			want:   "owner@example.com",
		},
		{
			name:   "Given a turn a share authorized, when the person is read, assert that it is the holder",
			params: map[string][]string{UserIDHeader: {"owner@example.com"}, UserHeader: {"holder@example.com"}},
			want:   "holder@example.com",
		},
		{
			name:   "Given a turn with an empty holder, when the person is read, assert that it is the owner",
			params: map[string][]string{UserIDHeader: {"owner@example.com"}, UserHeader: {" "}},
			want:   "owner@example.com",
		},
		{
			name:   "Given a turn without either header, when the person is read, assert that there is none",
			params: map[string][]string{},
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			ctx, _ := a2asrv.NewCallContext(t.Context(), a2asrv.NewServiceParams(scenario.params))

			require.Equal(t, scenario.want, PersonOfTurn(ctx))
		})
	}

	t.Run("Given a context without an A2A call, when the person is read, assert that there is none", func(t *testing.T) {
		require.Empty(t, PersonOfTurn(t.Context()))
	})
}

func TestWithGitIdentity(t *testing.T) {
	configured := []string{"PATH=/bin", "GIT_AUTHOR_NAME=sandbox", "GIT_COMMITTER_EMAIL=sandbox@localhost"}

	t.Run("Given a person whose ID is an email, when the environment is built, assert that git commits as them", func(t *testing.T) {
		require.Equal(t, []string{
			"PATH=/bin",
			"GIT_AUTHOR_NAME=person@example.com",
			"GIT_AUTHOR_EMAIL=person@example.com",
			"GIT_COMMITTER_NAME=person@example.com",
			"GIT_COMMITTER_EMAIL=person@example.com",
		}, WithGitIdentity(configured, "person@example.com"))
	})

	scenarios := []struct{ name, person string }{
		{"Given no person, when the environment is built, assert that it carries no identity", ""},
		{"Given an opaque principal ID, when the environment is built, assert that it carries no identity", "dHJ1c3RlZC1wcm94eTo.c3ViamVjdA"},
		{"Given a ServiceAccount, when the environment is built, assert that it carries no identity", "system:serviceaccount:kagent:caller"},
		{"Given a named address, when the environment is built, assert that it carries no identity", "Person <person@example.com>"},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			require.Equal(t, []string{"PATH=/bin"}, WithGitIdentity(configured, scenario.person))
		})
	}
}
