package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

type readerAuthenticator struct{}

func (readerAuthenticator) Authenticate(context.Context, http.Header, url.Values) (Session, error) {
	return SessionReaderSession{P: Principal{ID: "system:serviceaccount:platform:notifier"}}, nil
}

func (readerAuthenticator) UpstreamAuth(*http.Request, Session, string) error { return nil }

func TestTheSessionReaderIsRefusedOverHTTP(t *testing.T) {
	reached := false
	handler := AuthnMiddleware(readerAuthenticator{})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	require.Equal(t, http.StatusUnauthorized, recorder.Code)
	require.False(t, reached)
}
