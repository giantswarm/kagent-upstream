package grpcserver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	pkgauth "github.com/kagent-dev/kagent/go/core/pkg/auth"
)

// The session reader reads Sessions by ID and is refused on every other
// method and through a share, whatever the authorizer would answer.
func TestTheSessionReaderOnlyReadsSessions(t *testing.T) {
	policies := MethodPolicies{
		apiv1.SessionService_GetSession_FullMethodName:    pkgauth.AccessRead,
		apiv1.SessionService_ListSessions_FullMethodName:  pkgauth.AccessRead,
		apiv1.SessionService_DeleteSession_FullMethodName: pkgauth.AccessDelete,
	}
	authenticator := &testAuthenticator{session: pkgauth.SessionReaderSession{P: pkgauth.Principal{ID: "system:serviceaccount:platform:notifier"}}}
	call := func(ctx context.Context, method string) error {
		_, err := authenticationUnaryInterceptor(authenticator, &testShareStore{}, policies, nil, nil)(
			ctx, nil, &grpc.UnaryServerInfo{FullMethod: method},
			func(context.Context, any) (any, error) { return nil, nil },
		)
		return err
	}
	bearer := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer token"))

	require.NoError(t, call(bearer, apiv1.SessionService_GetSession_FullMethodName))
	for _, method := range []string{apiv1.SessionService_ListSessions_FullMethodName, apiv1.SessionService_DeleteSession_FullMethodName} {
		require.Equal(t, codes.PermissionDenied, status.Code(call(bearer, method)), method)
	}
	shared := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer token", "x-share-token", "share"))
	require.Equal(t, codes.PermissionDenied, status.Code(call(shared, apiv1.SessionService_GetSession_FullMethodName)), "a share never widens the reader")
}
