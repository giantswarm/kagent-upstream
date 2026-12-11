package a2agateway

import (
	"context"
	"net/http"
	"strings"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2aext"
	a2agrpc "github.com/a2aproject/a2a-go/v2/a2agrpc/v1"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	apia2a "github.com/kagent-dev/kagent/go/api/a2a"
	"github.com/kagent-dev/kagent/go/api/client"
	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
	"github.com/kagent-dev/kagent/go/core/pkg/auth"
)

// RuntimeDialer connects public gateway calls to the single root Actor used by
// the current v0 Session implementation. Replacing this component with a
// member-store-backed dialer is sufficient when runtime topology becomes
// explicit; the gateway handler does not depend on Actor naming or Atenet.
type RuntimeDialer struct {
	target        string
	transport     credentials.TransportCredentials
	authenticator auth.AuthProvider
}

// NewRuntimeDialer configures private A2A gRPC calls through Substrate's
// shared Atenet router; ate-target-actor selects the Actor.
func NewRuntimeDialer(cfg *configv1.SubstrateConfig, authenticator auth.AuthProvider) (*RuntimeDialer, error) {
	target, transport, err := substrate.RouterTransport(cfg)
	if err != nil {
		return nil, err
	}
	return &RuntimeDialer{target: target, transport: transport, authenticator: authenticator}, nil
}

func (d *RuntimeDialer) Dial(ctx context.Context, session *apiv1.Session) (*a2aclient.Client, error) {
	targetActor, err := substrate.ActorTargetFromHost(session.GetA2AAuthority())
	if err != nil {
		return nil, err
	}
	return a2aclient.NewFromEndpoints(ctx, []*a2atype.AgentInterface{{
		URL:             d.target,
		ProtocolBinding: a2atype.TransportProtocolGRPC,
		ProtocolVersion: a2atype.Version,
	}},
		a2agrpc.WithGRPCTransport(
			grpc.WithTransportCredentials(d.transport),
			grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
			grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(client.DefaultGRPCMaxMessageSize), grpc.MaxCallSendMsgSize(client.DefaultGRPCMaxMessageSize)),
		),
		a2aclient.WithCallInterceptors(
			a2aext.NewClientPropagator(nil),
			&upstreamAuthInterceptor{authenticator: d.authenticator, session: session, targetActor: targetActor},
		),
	)
}

// upstreamAuthInterceptor mirrors the current gateway's per-request auth
// forwarding. ServiceParams make the resulting headers transport-neutral: the
// A2A gRPC transport carries them as metadata to the private runtime.
type upstreamAuthInterceptor struct {
	a2aclient.PassthroughInterceptor
	authenticator auth.AuthProvider
	session       *apiv1.Session
	targetActor   string
}

func (u *upstreamAuthInterceptor) Before(ctx context.Context, req *a2aclient.Request) (context.Context, any, error) {
	httpRequest, err := http.NewRequestWithContext(auth.UpstreamMethodTo(ctx, req.Method), http.MethodPost, "http://"+req.BaseURL, nil)
	if err != nil {
		return ctx, nil, err
	}
	var reportingUsername string
	if session, ok := auth.AuthSessionFrom(ctx); ok {
		reportingUsername = session.Principal().ReportingUsername
		if err := u.authenticator.UpstreamAuth(httpRequest, session, u.session.GetId()); err != nil {
			return ctx, nil, err
		}
		// The runtime keys its session on x-user-id and the context id. On a
		// turn a share of this Session authorizes, the conversation is the
		// owner's: under the visitor's id the runtime finds no session and
		// starts an empty one in the same context. The visitor keeps their own
		// Authorization.
		if share, ok := auth.ShareContextFrom(ctx); ok && share.IsForSession(u.session.GetId()) {
			if holder := session.Principal().ID; holder != "" {
				httpRequest.Header.Set(apia2a.UserHeader, holder)
			}
			httpRequest.Header.Set("X-User-Id", share.UserID)
		}
	}
	for key, values := range httpRequest.Header {
		for _, value := range values {
			req.ServiceParams.Append(key, value)
		}
	}
	for key := range req.ServiceParams {
		if strings.EqualFold(key, apia2a.ReportingUsernameHeader) {
			delete(req.ServiceParams, key)
		}
	}
	if reportingUsername != "" {
		req.ServiceParams[apia2a.ReportingUsernameHeader] = []string{reportingUsername}
	}
	req.ServiceParams["ate-target-actor"] = []string{u.targetActor}
	req.ServiceParams[apia2a.ModelSessionHeader] = []string{u.session.GetId()}
	req.ServiceParams[apia2a.WorkingDirectoryHeader] = []string{substrate.WorkingDirectory(u.session)}
	// What the runtime sets the directory up from before the session's first
	// turn: the mirrors its clones borrow from, and the repositories the
	// admission named as moved since their last sync.
	if mirrors := substrate.MirrorsDirectory(u.session); mirrors != "" {
		req.ServiceParams[apia2a.MirrorsDirectoryHeader] = []string{mirrors}
	}
	if changed := u.session.GetChanged(); u.session.GetVolumeSource() != nil && len(changed) != 0 {
		req.ServiceParams[apia2a.ChangedRepositoriesHeader] = []string{strings.Join(changed, ",")}
	}
	return ctx, nil, nil
}
