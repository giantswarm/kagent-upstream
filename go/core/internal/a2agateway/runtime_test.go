package a2agateway

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"
	a2apb "github.com/a2aproject/a2a-go/v2/a2apb/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	apia2a "github.com/kagent-dev/kagent/go/api/a2a"
	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	authimpl "github.com/kagent-dev/kagent/go/core/internal/httpserver/auth"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
	"github.com/kagent-dev/kagent/go/core/pkg/auth"
)

type runtimeTestAuth struct {
	auth.AuthProvider
	methods               []string
	destinationSessionIDs []string
}

func (a *runtimeTestAuth) UpstreamAuth(req *http.Request, _ auth.Session, destinationSessionID string) error {
	method, _ := auth.UpstreamMethodFrom(req.Context())
	a.methods = append(a.methods, method)
	a.destinationSessionIDs = append(a.destinationSessionIDs, destinationSessionID)
	req.Header.Set("Authorization", "Bearer runtime-test")
	req.Header.Set("ate-target-actor", "wrong/actor")
	req.Header.Set(apia2a.ReportingUsernameHeader, "untrusted")
	return nil
}

func TestRuntimeDialerRoutesUnaryAndStreamingCalls(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	received := make(chan metadata.MD, 5)
	observe := func(ctx context.Context) error {
		md, _ := metadata.FromIncomingContext(ctx)
		received <- md
		return status.Error(codes.Unimplemented, "routing observed")
	}
	server := grpc.NewServer(
		grpc.UnaryInterceptor(func(ctx context.Context, _ any, _ *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
			return nil, observe(ctx)
		}),
		grpc.StreamInterceptor(func(_ any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, _ grpc.StreamHandler) error {
			return observe(stream.Context())
		}),
	)
	a2apb.RegisterA2AServiceServer(server, &a2apb.UnimplementedA2AServiceServer{})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	authenticator := &runtimeTestAuth{}
	dialer, err := NewRuntimeDialer(&configv1.SubstrateConfig{RouterUrl: new("http://" + listener.Addr().String())}, authenticator)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ctx = auth.AuthSessionTo(ctx, auth.ControlPlaneSession{})
	client, err := dialer.Dial(ctx, &apiv1.Session{
		Id: "session", A2AAuthority: substrate.ActorHost("team", "session-session", ""),
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Destroy()) })

	send := &a2atype.SendMessageRequest{Message: a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart("hello"))}
	subscribe := &a2atype.SubscribeToTaskRequest{ID: "task"}
	get := &a2atype.GetTaskRequest{ID: "task"}
	cancelTask := &a2atype.CancelTaskRequest{ID: "task"}
	_, err = client.SendMessage(ctx, send)
	require.Error(t, err)
	for _, err := range client.SendStreamingMessage(ctx, send) {
		require.Error(t, err)
	}
	for _, err := range client.SubscribeToTask(ctx, subscribe) {
		require.Error(t, err)
	}
	_, err = client.GetTask(ctx, get)
	require.Error(t, err)
	_, err = client.CancelTask(ctx, cancelTask)
	require.Error(t, err)
	require.Equal(t, []string{"SendMessage", "SendStreamingMessage", "SubscribeToTask", "GetTask", "CancelTask"}, authenticator.methods)
	require.Equal(t, []string{"session", "session", "session", "session", "session"}, authenticator.destinationSessionIDs)
	for range 5 {
		select {
		case md := <-received:
			require.Equal(t, []string{"team/session-session"}, md.Get("ate-target-actor"))
			require.Equal(t, []string{"Bearer runtime-test"}, md.Get("authorization"))
			require.Empty(t, md.Get(apia2a.ReportingUsernameHeader))
			require.Equal(t, []string{substrate.DurableWorkingDirectory}, md.Get("x-kagent-working-directory"), "a session without a volume works in its durable directory")
			require.Equal(t, []string{listener.Addr().String()}, md.Get(":authority"))
		case <-ctx.Done():
			t.Fatal("runtime did not receive every call")
		}
	}
}

type visitorAuth struct{ auth.AuthProvider }

func (visitorAuth) UpstreamAuth(req *http.Request, session auth.Session, _ string) error {
	return auth.ForwardCredential(req, session)
}

// A shared turn runs under the owner's x-user-id and names the holder who
// sent it in x-kagent-user; any other turn names its sender in x-user-id only.
func TestRuntimeDialerRunsASharedTurnInTheOwnersSession(t *testing.T) {
	for _, test := range []struct {
		name       string
		share      *auth.ShareContext
		want       string
		wantSender []string
	}{
		{name: "own turn", want: "visitor"},
		{name: "share of the dialed Session", share: &auth.ShareContext{SessionID: "session", UserID: "owner", Writable: true}, want: "owner", wantSender: []string{"visitor"}},
		{name: "share of another Session", share: &auth.ShareContext{SessionID: "other", UserID: "owner", Writable: true}, want: "visitor"},
	} {
		t.Run(test.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			received := make(chan metadata.MD, 1)
			server := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, _ any, _ *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
				md, _ := metadata.FromIncomingContext(ctx)
				received <- md
				return nil, status.Error(codes.Unimplemented, "routing observed")
			}))
			a2apb.RegisterA2AServiceServer(server, &a2apb.UnimplementedA2AServiceServer{})
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(server.Stop)
			dialer, err := NewRuntimeDialer(&configv1.SubstrateConfig{RouterUrl: new("http://" + listener.Addr().String())}, visitorAuth{})
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			ctx = auth.AuthSessionTo(ctx, &authimpl.SimpleSession{P: auth.Principal{ID: "visitor", ReportingUsername: "visitor@example.test"}})
			if test.share != nil {
				ctx = auth.ShareContextTo(ctx, test.share)
			}
			client, err := dialer.Dial(ctx, &apiv1.Session{
				Id: "session", A2AAuthority: substrate.ActorHost("team", "session-session", ""),
			})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Destroy()) })

			_, err = client.SendMessage(ctx, &a2atype.SendMessageRequest{Message: a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart("hello"))})
			require.Error(t, err)
			md := <-received
			require.Equal(t, []string{test.want}, md.Get("x-user-id"))
			require.Equal(t, []string{"session"}, md.Get(apia2a.ModelSessionHeader))
			require.Equal(t, test.wantSender, md.Get(apia2a.UserHeader))
			require.Equal(t, []string{"visitor@example.test"}, md.Get(apia2a.ReportingUsernameHeader))
		})
	}
}

func TestRuntimeDialerNamesTheSessionsWorkspace(t *testing.T) {
	workspace := &apiv1.SessionVolumeSource{
		Volume: &apiv1.SessionVolume{CsiDriver: "nfs.csi.k8s.io", VolumeHandle: "workspace"},
		Mounts: []*apiv1.SessionVolumeMount{
			{MountPath: substrate.WorkspaceMountPath, SubPath: "sessions/one"},
			{MountPath: substrate.MirrorsMountPath, SubPath: "mirrors", ReadOnly: true},
		},
	}
	for _, test := range []struct {
		name               string
		session            *apiv1.Session
		directory, mirrors string
		changed            []string
	}{
		{name: "durable data", session: &apiv1.Session{Id: "session"}, directory: substrate.DurableWorkingDirectory},
		{name: "workspace volume", session: &apiv1.Session{Id: "session", VolumeSource: workspace, Changed: []string{"acme/api", "acme/web"}},
			directory: substrate.WorkspaceMountPath, mirrors: substrate.MirrorsMountPath, changed: []string{"acme/api,acme/web"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			received := make(chan metadata.MD, 1)
			server := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, _ any, _ *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
				md, _ := metadata.FromIncomingContext(ctx)
				received <- md
				return nil, status.Error(codes.Unimplemented, "routing observed")
			}))
			a2apb.RegisterA2AServiceServer(server, &a2apb.UnimplementedA2AServiceServer{})
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(server.Stop)
			dialer, err := NewRuntimeDialer(&configv1.SubstrateConfig{RouterUrl: new("http://" + listener.Addr().String())}, &runtimeTestAuth{})
			require.NoError(t, err)
			ctx := auth.AuthSessionTo(t.Context(), auth.ControlPlaneSession{})
			test.session.A2AAuthority = substrate.ActorHost("team", "session-session", "")
			client, err := dialer.Dial(ctx, test.session)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Destroy()) })
			_, err = client.GetTask(ctx, &a2atype.GetTaskRequest{ID: "task"})
			require.Error(t, err)
			md := <-received
			require.Equal(t, []string{test.directory}, md.Get(apia2a.WorkingDirectoryHeader))
			if test.mirrors == "" {
				require.Empty(t, md.Get(apia2a.MirrorsDirectoryHeader))
			} else {
				require.Equal(t, []string{test.mirrors}, md.Get(apia2a.MirrorsDirectoryHeader))
			}
			require.Equal(t, test.changed, md.Get(apia2a.ChangedRepositoriesHeader))
		})
	}
}
