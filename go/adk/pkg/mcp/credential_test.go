package mcp

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/stretchr/testify/require"

	"github.com/kagent-dev/kagent/go/adk/pkg/models"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/pkg/credential"
)

func TestRequiresCallerCredential(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		agent     *configv1.ADKAgentConfig
		propagate bool
		want      bool
	}{
		{name: "no remote tools", agent: &configv1.ADKAgentConfig{}, propagate: true},
		{name: "global forwarding", agent: &configv1.ADKAgentConfig{HttpTools: []*configv1.ADKHTTPMCPServerConfig{{}}}, propagate: true, want: true},
		{name: "disabled forwarding", agent: &configv1.ADKAgentConfig{HttpTools: []*configv1.ADKHTTPMCPServerConfig{{}}}},
		{name: "explicit forwarding", agent: &configv1.ADKAgentConfig{HttpTools: []*configv1.ADKHTTPMCPServerConfig{{AllowedHeaders: []string{"aUtHoRiZaTiOn"}}}}, want: true},
		{name: "static authorization", agent: &configv1.ADKAgentConfig{HttpTools: []*configv1.ADKHTTPMCPServerConfig{{Params: &configv1.ADKHTTPConnectionParams{Headers: map[string]string{"authorization": "Bearer configured"}}}}}, propagate: true},
		{name: "passthrough overrides static", agent: &configv1.ADKAgentConfig{HttpTools: []*configv1.ADKHTTPMCPServerConfig{{TokenPassthrough: true, Params: &configv1.ADKHTTPConnectionParams{Headers: map[string]string{"authorization": "Bearer configured"}}}}}, want: true},
		{name: "SSE passthrough", agent: &configv1.ADKAgentConfig{SseTools: []*configv1.ADKSSEMCPServerConfig{{TokenPassthrough: true}}}, want: true},
		{name: "subagent passthrough", agent: &configv1.ADKAgentConfig{SubAgents: []*configv1.ADKAgentConfig{{HttpTools: []*configv1.ADKHTTPMCPServerConfig{{TokenPassthrough: true}}}}}, want: true},
		{name: "model passthrough", agent: &configv1.ADKAgentConfig{Model: &configv1.ADKModelConfig{ApiKeyPassthrough: true}}, want: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			require.Equal(t, scenario.want, RequiresCallerCredential(scenario.agent, scenario.propagate))
		})
	}
}

func TestTransportRefusesExpiredCallerCredential(t *testing.T) {
	for _, scenario := range []struct {
		name        string
		propagate   bool
		allowed     []string
		static      map[string]string
		dynamic     DynamicHeaderProvider
		passthrough bool
		wantExpiry  bool
	}{
		{name: "propagated", propagate: true, wantExpiry: true},
		{name: "allowed", allowed: []string{"authorization"}, wantExpiry: true},
		{name: "passthrough", passthrough: true, wantExpiry: true},
		{name: "disabled"},
		{name: "static", propagate: true, static: map[string]string{"Authorization": "Bearer configured"}},
		{name: "dynamic", propagate: true, dynamic: func(context.Context) map[string]string { return map[string]string{"Authorization": "Bearer exchanged"} }},
	} {
		t.Run("Given "+scenario.name+" authorization, when the caller bearer expires, assert that only caller-authorized requests are refused", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				payload := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, time.Now().Add(time.Minute).Unix()))
				bearer := "Bearer e30." + payload + ".signature"
				ctx, _ := a2asrv.NewCallContext(t.Context(), a2asrv.NewServiceParams(map[string][]string{"Authorization": {bearer}}))
				ctx = context.WithValue(ctx, models.BearerTokenKey, strings.TrimPrefix(bearer, "Bearer "))
				transport := &credentialTransport{}
				roundTripper := &headerRoundTripper{base: transport, propagateToken: scenario.propagate, allowedHeaders: scenario.allowed, headers: scenario.static, headerProvider: scenario.dynamic, tokenPassthrough: scenario.passthrough}
				request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://muster.example/mcp", nil)
				require.NoError(t, err)
				response, err := roundTripper.RoundTrip(request)
				require.NoError(t, err)
				require.NoError(t, response.Body.Close())
				require.Equal(t, 1, transport.calls)
				time.Sleep(time.Minute)
				response, err = roundTripper.RoundTrip(request)
				if scenario.wantExpiry {
					require.ErrorIs(t, err, credential.ErrExpired)
					require.Nil(t, response)
					require.Equal(t, 1, transport.calls)
				} else {
					require.NoError(t, err)
					require.NoError(t, response.Body.Close())
					require.Equal(t, 2, transport.calls)
				}
			})
		})
	}
}

type credentialTransport struct{ calls int }

func (c *credentialTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	c.calls++
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("ok")), Request: request}, nil
}
