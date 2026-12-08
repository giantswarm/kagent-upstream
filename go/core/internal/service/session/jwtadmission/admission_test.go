package jwtadmission

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/lestrrat-go/jwx/jwk"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/core/internal/service/serviceerrors"
)

const (
	testIssuer   = "https://grants.example.com"
	testAudience = "kagent"
)

type issuer struct {
	key    *ecdsa.PrivateKey
	kid    string
	server *httptest.Server
}

func newIssuer(t *testing.T) *issuer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	i := &issuer{key: key, kid: "grant-key-1"}
	i.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		public, err := jwk.New(&i.key.PublicKey)
		require.NoError(t, err)
		require.NoError(t, public.Set(jwk.KeyIDKey, i.kid))
		set := jwk.NewSet()
		set.Add(public)
		require.NoError(t, json.NewEncoder(w).Encode(set))
	}))
	t.Cleanup(i.server.Close)
	return i
}

func (i *issuer) admission(t *testing.T) *Admission {
	t.Helper()
	admission, err := New(t.Context(), &configv1.JWTSessionAdmissionConfig{
		JwksUrl: i.server.URL + "/keys", Issuer: testIssuer, Audience: testAudience,
	}, i.server.Client())
	require.NoError(t, err)
	return admission
}

func (i *issuer) sign(t *testing.T, mutate func(jwt.MapClaims)) string {
	t.Helper()
	claims := jwt.MapClaims{
		"iss": testIssuer, "aud": testAudience, "sub": "alice",
		"exp": time.Now().Add(time.Minute).Unix(), "nbf": time.Now().Add(-time.Minute).Unix(),
		"agent_namespace": "team-a",
		"volume":          map[string]any{"driver": "nfs.csi.k8s.io", "handle": "nfs-server/exports/workspaces"},
		"mounts":          []any{map[string]any{"sub_path": "sessions/${SESSION_ID}"}, map[string]any{"sub_path": "mirrors", "read_only": true}},
		"changed":         []any{"giantswarm/kagent"},
	}
	if mutate != nil {
		mutate(claims)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = i.kid
	signed, err := token.SignedString(i.key)
	require.NoError(t, err)
	return signed
}

func source() *apiv1.SessionVolumeSource {
	return &apiv1.SessionVolumeSource{
		Volume: &apiv1.SessionVolume{CsiDriver: "nfs.csi.k8s.io", VolumeHandle: "nfs-server/exports/workspaces"},
		Mounts: []*apiv1.SessionVolumeMount{
			{SubPath: "sessions/${SESSION_ID}", MountPath: "/workspace"},
			{SubPath: "mirrors", MountPath: "/mirrors", ReadOnly: true},
		},
	}
}

var agent = &apiv1.ResourceReference{Namespace: "team-a", Name: "assistant"}

func TestAdmitsAValidGrant(t *testing.T) {
	grants := newIssuer(t)
	admitted, err := grants.admission(t).Admit(t.Context(), "alice", agent, source(), grants.sign(t, nil))
	require.NoError(t, err)
	require.Equal(t, []string{"giantswarm/kagent"}, admitted.Changed)
}

func TestRefusesEachBrokenGrant(t *testing.T) {
	grants := newIssuer(t)
	admission := grants.admission(t)
	for _, test := range []struct {
		name   string
		caller string
		mutate func(jwt.MapClaims)
		source func(*apiv1.SessionVolumeSource)
		want   string
	}{
		{name: "another person", caller: "bob", want: "another person"},
		{name: "another namespace", mutate: func(c jwt.MapClaims) { c["agent_namespace"] = "team-b" }, want: "another namespace"},
		{name: "no namespace", mutate: func(c jwt.MapClaims) { delete(c, "agent_namespace") }, want: "another namespace"},
		{name: "another volume", mutate: func(c jwt.MapClaims) {
			c["volume"] = map[string]any{"driver": "nfs.csi.k8s.io", "handle": "other"}
		}, want: "another volume"},
		{name: "a mount it does not allow", source: func(s *apiv1.SessionVolumeSource) { s.Mounts[0].SubPath = "sessions/other" }, want: "does not allow the read-write mount"},
		{name: "a read-only allowance mounted read-write", mutate: func(c jwt.MapClaims) {
			c["mounts"] = []any{map[string]any{"sub_path": "sessions/${SESSION_ID}", "read_only": true}, map[string]any{"sub_path": "mirrors", "read_only": true}}
		}, want: "does not allow the read-write mount"},
		{name: "expired", mutate: func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, want: "expired"},
		{name: "another issuer", mutate: func(c jwt.MapClaims) { c["iss"] = "https://elsewhere.example.com" }, want: "unknown issuer"},
		{name: "another audience", mutate: func(c jwt.MapClaims) { c["aud"] = "other" }, want: "another audience"},
		{name: "a malformed changed entry", mutate: func(c jwt.MapClaims) { c["changed"] = []any{"../etc"} }, want: "not <owner>/<repository>"},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller := test.caller
			if caller == "" {
				caller = "alice"
			}
			requested := source()
			if test.source != nil {
				test.source(requested)
			}
			_, err := admission.Admit(t.Context(), caller, agent, requested, grants.sign(t, test.mutate))
			require.True(t, serviceerrors.IsCode(err, serviceerrors.CodePermissionDenied), "Admit() error = %v", err)
			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestAKeyTheIssuerDoesNotPublishIsUnknown(t *testing.T) {
	grants := newIssuer(t)
	admission := grants.admission(t)
	other := newIssuer(t)
	_, err := admission.Admit(t.Context(), "alice", agent, source(), other.sign(t, nil))
	require.True(t, serviceerrors.IsCode(err, serviceerrors.CodePermissionDenied), "Admit() error = %v", err)
}

func TestARotatedKeyVerifiesWithoutARestart(t *testing.T) {
	grants := newIssuer(t)
	admission := grants.admission(t)
	_, err := admission.Admit(t.Context(), "alice", agent, source(), grants.sign(t, nil))
	require.NoError(t, err)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	grants.key, grants.kid = key, "grant-key-2"
	_, err = admission.Admit(t.Context(), "alice", agent, source(), grants.sign(t, nil))
	require.NoError(t, err, "a grant with an unknown key id refetches the keys")
}

func TestUnreachableKeysAreUnavailable(t *testing.T) {
	grants := newIssuer(t)
	admission := grants.admission(t)
	token := grants.sign(t, nil)
	grants.server.Close()
	_, err := admission.Admit(t.Context(), "alice", agent, source(), token)
	require.True(t, serviceerrors.IsCode(err, serviceerrors.CodeUnavailable), "Admit() error = %v", err)
}

func TestPlainHTTPKeysNeedExplicitConsent(t *testing.T) {
	config := &configv1.JWTSessionAdmissionConfig{JwksUrl: "http://grants.kagent.svc/keys", Issuer: testIssuer, Audience: testAudience}
	_, err := New(t.Context(), config, nil)
	require.ErrorIs(t, err, ErrPlainHTTP)
	config.AllowHttp = true
	_, err = New(t.Context(), config, nil)
	require.NoError(t, err)

	_, err = Refused{Cause: ErrPlainHTTP}.Admit(t.Context(), "alice", agent, source(), "grant")
	require.True(t, serviceerrors.IsCode(err, serviceerrors.CodeFailedPrecondition), "Refused.Admit() error = %v", err)
}
