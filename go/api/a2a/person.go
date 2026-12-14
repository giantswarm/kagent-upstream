package a2a

import (
	"context"
	"net/mail"
	"slices"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

// UserIDHeader names the session's owner on every turn the controller's
// gateway forwards to a runtime.
const UserIDHeader = "x-user-id"

// gitIdentityVariables are the variables git takes a commit's author and
// committer from.
var gitIdentityVariables = []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"}

// PersonOfTurn returns who sent the turn of the A2A call that owns ctx: the
// share holder in UserHeader on a turn a share authorizes, otherwise the
// session's owner in UserIDHeader. It is empty for a call that names neither.
func PersonOfTurn(ctx context.Context) string {
	callCtx, ok := a2asrv.CallContextFrom(ctx)
	if !ok || callCtx == nil {
		return ""
	}
	params := callCtx.ServiceParams()
	for _, header := range []string{UserHeader, UserIDHeader} {
		if values, _ := params.Get(header); len(values) > 0 {
			if person := strings.TrimSpace(values[0]); person != "" {
				return person
			}
		}
	}
	return ""
}

// WithGitIdentity returns environment with git's author and committer set to
// person, which is both the name and the email. Only a person whose ID is a
// bare email address gets an identity: an authenticator that keys people by
// their verified email forwards it as is, and any other ID (an opaque
// principal, a ServiceAccount) is not an address to commit under. An identity
// environment already carries is dropped either way, so without a person git's
// own error stands rather than a stand-in author.
func WithGitIdentity(environment []string, person string) []string {
	result := make([]string, 0, len(environment)+len(gitIdentityVariables))
	for _, variable := range environment {
		name, _, _ := strings.Cut(variable, "=")
		if !slices.Contains(gitIdentityVariables, name) {
			result = append(result, variable)
		}
	}
	if !isBareAddress(person) {
		return result
	}
	for _, name := range gitIdentityVariables {
		result = append(result, name+"="+person)
	}
	return result
}

func isBareAddress(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Name == "" && address.Address == value
}
