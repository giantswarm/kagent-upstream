// Package jwtadmission admits a Session volume source with a short-lived JWT
// grant: signed by an issuer the installation trusts, verified against the
// issuer's published JWKS, naming the caller, the namespace of the Agent the
// Session may run on, the volume and the mounts of it the Session may have.
package jwtadmission

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/lestrrat-go/jwx/jwk"

	apia2a "github.com/kagent-dev/kagent/go/api/a2a"
	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/core/internal/service/serviceerrors"
	"github.com/kagent-dev/kagent/go/core/internal/service/session"
)

const (
	// leeway absorbs the clock skew between the issuer and the controller on
	// exp and nbf.
	leeway = 30 * time.Second
	// keysMaxAge is how long fetched keys are trusted before the JWKS is read
	// again, so a key the issuer withdrew stops verifying.
	keysMaxAge = 10 * time.Minute
	// unknownKeyRefresh bounds how often a grant with an unknown key id
	// refetches the JWKS, so unknown key ids cannot hammer the issuer.
	unknownKeyRefresh = 10 * time.Second
)

// signingMethods are the algorithms a grant may be signed with.
var signingMethods = []string{"ES256", "ES384", "RS256", "PS256"}

var (
	// errUnknownKey is a grant signed by a key the issuer does not publish.
	errUnknownKey = errors.New("unknown signing key")
	// errKeysUnavailable is a JWKS that could not be read.
	errKeysUnavailable = errors.New("JWKS unavailable")
	// ErrPlainHTTP is New's refusal of a plain http JWKS URL the configuration
	// does not allow.
	ErrPlainHTTP = errors.New("the keys could be replaced in transit; use https, or allow http explicitly")
)

// Admission verifies workspace grants. It is safe for concurrent use.
type Admission struct {
	issuer, audience, jwksURL string
	keys                      *jwk.AutoRefresh

	mu          sync.Mutex
	lastRefresh time.Time
}

// Refused is the admission a configuration New refused leaves the controller
// with: it refuses every grant with Cause, so a misconfigured admission refuses
// Session volume sources and stops nothing else.
type Refused struct {
	Cause error
}

// Admit refuses the grant: the installation's admission is misconfigured.
func (r Refused) Admit(context.Context, string, *apiv1.ResourceReference, *apiv1.SessionVolumeSource, string) (session.Admitted, error) {
	return session.Admitted{}, serviceerrors.NewFailedPrecondition("this installation's Session admission is misconfigured and admits no volume source", r.Cause)
}

// New returns the admission for config. It fetches no key until the first
// grant arrives, so an unreachable issuer never stops the controller.
func New(ctx context.Context, config *configv1.JWTSessionAdmissionConfig, client *http.Client) (*Admission, error) {
	location, err := url.Parse(config.GetJwksUrl())
	if err != nil || (location.Scheme != "https" && location.Scheme != "http") || location.Host == "" {
		return nil, fmt.Errorf("JWKS URL %q is not an absolute https URL", config.GetJwksUrl())
	}
	if location.Scheme == "http" && !config.GetAllowHttp() {
		return nil, fmt.Errorf("JWKS URL %q is plain http: %w", config.GetJwksUrl(), ErrPlainHTTP)
	}
	if config.GetIssuer() == "" || config.GetAudience() == "" {
		return nil, errors.New("a JWT admission needs an issuer and an audience")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	keys := jwk.NewAutoRefresh(ctx)
	keys.Configure(location.String(), jwk.WithHTTPClient(client), jwk.WithRefreshInterval(keysMaxAge))
	return &Admission{issuer: config.GetIssuer(), audience: config.GetAudience(), jwksURL: location.String(), keys: keys}, nil
}

// volume is the grant's volume claim: a CSI volume by its driver and handle.
type volume struct {
	Driver string `json:"driver"`
	Handle string `json:"handle"`
}

// mount is a directory of the volume the grant allows, spelled as a volume
// source's sub-path ("sessions/${SESSION_ID}"). A read-write allowance also
// admits the directory read-only.
type mount struct {
	SubPath  string `json:"sub_path"`
	ReadOnly bool   `json:"read_only,omitempty"`
}

// claims is a grant's payload. A grant issued for the 1.x line may also carry
// providers: they grant nothing here, since a Session's egress credentials
// are the person's own, resolved by the installation's credential provider.
type claims struct {
	jwt.RegisteredClaims
	// AgentNamespace is the namespace of the Agents the grant admits a Session
	// on: a workspace's grant opens its volume to that namespace's Agents only.
	AgentNamespace string   `json:"agent_namespace"`
	Volume         volume   `json:"volume"`
	Mounts         []mount  `json:"mounts"`
	Changed        []string `json:"changed,omitempty"`
}

// Admit verifies token and admits caller to a Session of agent on source with
// the grant's changed repositories. Every refusal is PermissionDenied with its
// reason, except an issuer whose keys cannot be fetched, which is Unavailable:
// the grant may well be valid.
func (a *Admission) Admit(ctx context.Context, caller string, agent *apiv1.ResourceReference, source *apiv1.SessionVolumeSource, token string) (session.Admitted, error) {
	if token == "" {
		return session.Admitted{}, serviceerrors.NewPermissionDenied("no admission grant", nil)
	}
	if source == nil {
		return session.Admitted{}, serviceerrors.NewInvalidArgument("an admission grant admits a volume_source and the request names none", nil)
	}
	grant := &claims{}
	_, err := jwt.ParseWithClaims(token, grant, func(token *jwt.Token) (any, error) {
		kid, _ := token.Header["kid"].(string)
		if kid == "" {
			return nil, errUnknownKey
		}
		return a.key(ctx, kid, token.Method.Alg())
	},
		jwt.WithValidMethods(signingMethods),
		jwt.WithIssuer(a.issuer), jwt.WithAudience(a.audience),
		jwt.WithExpirationRequired(), jwt.WithLeeway(leeway),
	)
	if err != nil {
		return session.Admitted{}, refusal(err)
	}
	if grant.Subject != caller {
		return session.Admitted{}, serviceerrors.NewPermissionDenied("admission grant names another person", nil)
	}
	// A grant without the claim is refused too: it names no namespace, so it
	// would admit a Session on an Agent in any.
	if grant.AgentNamespace == "" || grant.AgentNamespace != agent.GetNamespace() {
		return session.Admitted{}, serviceerrors.NewPermissionDenied("admission grant is for another namespace", nil)
	}
	if err := allows(grant, source); err != nil {
		return session.Admitted{}, err
	}
	for _, changed := range grant.Changed {
		// The runtime fetches <owner>/<repository> only: anything else would be
		// admitted and never fetched.
		if !apia2a.ValidRepository(changed) {
			return session.Admitted{}, serviceerrors.NewPermissionDenied(fmt.Sprintf("admission grant is malformed: changed repository %q is not <owner>/<repository>", changed), nil)
		}
	}
	return session.Admitted{Changed: grant.Changed}, nil
}

// key returns the public key kid names, refetching the JWKS at most every
// unknownKeyRefresh when the cached keys do not have it, so a rotation needs
// no restart.
func (a *Admission) key(ctx context.Context, kid, alg string) (any, error) {
	keys, err := a.keys.Fetch(ctx, a.jwksURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errKeysUnavailable, err)
	}
	key, ok := keys.LookupKeyID(kid)
	if !ok {
		a.mu.Lock()
		refresh := time.Since(a.lastRefresh) >= unknownKeyRefresh
		if refresh {
			a.lastRefresh = time.Now()
		}
		a.mu.Unlock()
		if !refresh {
			return nil, errUnknownKey
		}
		if keys, err = a.keys.Refresh(ctx, a.jwksURL); err != nil {
			return nil, fmt.Errorf("%w: %w", errKeysUnavailable, err)
		}
		if key, ok = keys.LookupKeyID(kid); !ok {
			return nil, errUnknownKey
		}
	}
	if (key.Algorithm() != "" && key.Algorithm() != alg) || (key.KeyUsage() != "" && key.KeyUsage() != "sig") {
		return nil, errUnknownKey
	}
	var public any
	if err := key.Raw(&public); err != nil {
		return nil, fmt.Errorf("decode the grant's signing key: %w", err)
	}
	return public, nil
}

// refusal maps a failed verification to its named reason, most specific
// first. Key material and the token never reach the message.
func refusal(err error) error {
	for _, reason := range []struct {
		cause   error
		message string
	}{
		{errUnknownKey, "admission grant is signed by an unknown key"},
		{jwt.ErrTokenSignatureInvalid, "admission grant signature is invalid"},
		{jwt.ErrTokenInvalidIssuer, "admission grant is from an unknown issuer"},
		{jwt.ErrTokenInvalidAudience, "admission grant is for another audience"},
		{jwt.ErrTokenExpired, "admission grant expired"},
		{jwt.ErrTokenNotValidYet, "admission grant is not valid yet"},
	} {
		if errors.Is(err, reason.cause) {
			return serviceerrors.NewPermissionDenied(reason.message, err)
		}
	}
	if errors.Is(err, errKeysUnavailable) {
		return serviceerrors.NewUnavailable("admission grant keys are unavailable", err)
	}
	return serviceerrors.NewPermissionDenied("admission grant is malformed", err)
}

// allows refuses a source on another volume than the grant's, or with a mount
// the grant does not allow.
func allows(grant *claims, source *apiv1.SessionVolumeSource) error {
	if grant.Volume.Driver != source.GetVolume().GetCsiDriver() || grant.Volume.Handle != source.GetVolume().GetVolumeHandle() {
		return serviceerrors.NewPermissionDenied("admission grant names another volume", nil)
	}
	for _, requested := range source.GetMounts() {
		if !mountAllowed(grant.Mounts, requested) {
			access := "read-only"
			if !requested.GetReadOnly() {
				access = "read-write"
			}
			return serviceerrors.NewPermissionDenied(fmt.Sprintf("admission grant does not allow the %s mount of %q", access, requested.GetSubPath()), nil)
		}
	}
	return nil
}

func mountAllowed(allowed []mount, requested *apiv1.SessionVolumeMount) bool {
	for _, allowance := range allowed {
		if allowance.SubPath == requested.GetSubPath() && (requested.GetReadOnly() || !allowance.ReadOnly) {
			return true
		}
	}
	return false
}
