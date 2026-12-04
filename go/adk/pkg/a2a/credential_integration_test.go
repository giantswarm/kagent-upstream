package a2a

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	adkagent "google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/kagent-dev/kagent/go/adk/pkg/mcp"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/pkg/credential"
)

func TestCredentialExpiryOverA2AAndMCP(t *testing.T) {
	var expiredRequests atomic.Int32
	var calls atomic.Int32
	mcpServer := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "expiry", Version: "1"}, nil)
	mcpsdk.AddTool(mcpServer, &mcpsdk.Tool{Name: "echo"}, func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
		calls.Add(1)
		return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "ok"}}}, nil, nil
	})
	mcpHandler := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return mcpServer }, &mcpsdk.StreamableHTTPOptions{Stateless: true})
	mcpHTTP := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		expiry, known := credential.BearerExpiry(request.Header.Get("Authorization"))
		if !known || !time.Now().Before(expiry) {
			expiredRequests.Add(1)
			http.Error(response, "expired credential", http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(response, request)
	}))
	t.Cleanup(mcpHTTP.Close)
	toolsets := mcp.CreateToolsets(t.Context(), []*configv1.ADKHTTPMCPServerConfig{{
		Params: &configv1.ADKHTTPConnectionParams{Url: mcpHTTP.URL}, TokenPassthrough: true,
	}}, nil, nil, false, nil)
	require.Len(t, toolsets, 1)
	var turns atomic.Int32
	agent, err := adkagent.New(adkagent.Config{
		Name: "expiry-agent",
		Run: func(invocation adkagent.InvocationContext) iter.Seq2[*adksession.Event, error] {
			return func(yield func(*adksession.Event, error) bool) {
				toolContext := adkagent.NewToolContext(invocation, "echo-call", &adksession.EventActions{}, nil)
				tools, err := toolsets[0].Tools(toolContext)
				if err != nil {
					yield(nil, err)
					return
				}
				if len(tools) != 1 {
					yield(nil, fmt.Errorf("expected one MCP tool, got %d", len(tools)))
					return
				}
				runnable := tools[0].(interface {
					Run(adkagent.Context, any) (map[string]any, error)
				})
				if _, err := runnable.Run(toolContext, map[string]any{}); err != nil {
					yield(nil, err)
					return
				}
				if turns.Add(1) == 1 {
					<-invocation.Done()
					yield(nil, invocation.Err())
					return
				}
				event := adksession.NewEvent(invocation, invocation.InvocationID())
				event.Author = invocation.Agent().Name()
				event.LLMResponse = model.LLMResponse{Content: genai.NewContentFromText("continued", genai.RoleModel)}
				yield(event, nil)
			}
		},
	})
	require.NoError(t, err)
	executor, err := NewKAgentExecutor(KAgentExecutorConfig{
		AppName: "app", SessionService: adksession.InMemoryService(), Logger: slog.New(slog.DiscardHandler),
		RunnerConfig: runner.Config{AppName: "app", Agent: agent}, CallerCredentialRequired: true,
	})
	require.NoError(t, err)
	a2aHTTP := httptest.NewServer(a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(executor)))
	t.Cleanup(a2aHTTP.Close)
	a2aHTTP.Client().Timeout = 10 * time.Second

	first := sendCredentialTurn(t, a2aHTTP, time.Now().Add(2*time.Second), "start")
	require.Equal(t, a2atype.TaskStateFailed, first.Status.State)
	require.Equal(t, credential.ErrExpired.Error(), first.Status.Message.Parts[0].Text())
	require.EqualValues(t, 1, calls.Load())
	second := sendCredentialTurn(t, a2aHTTP, time.Now().Add(time.Hour), "continue")
	require.Equal(t, a2atype.TaskStateCompleted, second.Status.State)
	require.Equal(t, first.ContextID, second.ContextID)
	require.NotEqual(t, first.ID, second.ID)
	require.EqualValues(t, 2, calls.Load())
	require.Zero(t, expiredRequests.Load())
}

func sendCredentialTurn(t *testing.T, server *httptest.Server, expiry time.Time, text string) *a2atype.Task {
	t.Helper()
	message := a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart(text))
	message.ContextID = "credential-conversation"
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": message.ID, "method": "SendMessage", "params": &a2atype.SendMessageRequest{Message: message}})
	require.NoError(t, err)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, bytes.NewReader(body))
	require.NoError(t, err)
	payload := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, expiry.Unix()))
	request.Header.Set("Authorization", "Bearer e30."+payload+".signature")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(a2atype.SvcParamVersion, string(a2atype.Version))
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	var result struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	require.NoError(t, json.NewDecoder(response.Body).Decode(&result))
	require.Empty(t, result.Error)
	var event a2atype.StreamResponse
	require.NoError(t, json.Unmarshal(result.Result, &event))
	task, ok := event.Event.(*a2atype.Task)
	require.True(t, ok)
	return task
}
