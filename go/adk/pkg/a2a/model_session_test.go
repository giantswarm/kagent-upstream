// Copyright 2026 The kagent Authors
// SPDX-License-Identifier: Apache-2.0

package a2a

import (
	"context"
	"io"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/stretchr/testify/require"
	adkagent "google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/kagent-dev/kagent/go/adk/pkg/config"
	"github.com/kagent-dev/kagent/go/adk/pkg/models"
	apia2a "github.com/kagent-dev/kagent/go/api/a2a"
)

func TestModelCallReportsTheAgentSessionAndAuthenticatedSender(t *testing.T) {
	received := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.Header.Clone()
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("provider request path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"test","object":"chat.completion","model":"metered","choices":[{"index":0,"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}]}`)
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"runtime":{"name":"runnable","namespace":"team"},"agent":{"name":"assistant","model":{"model":"metered","openai":{},"headers":{"X-KAGENT-AGENT":"configured-agent","X-Kagent-Agent-Namespace":"configured-namespace","x-kagent-user":"configured-user","x-kagent-agent-instance-id":"configured-session"}}}}`), 0600))
	compiled, err := config.LoadAgentConfig(path)
	require.NoError(t, err)
	llm, err := models.NewOpenAIModel(t.Context(), &models.OpenAIConfig{Model: "metered", BaseUrl: server.URL + "/v1", APIKey: "test-provider-key", TransportConfig: models.TransportConfig{Headers: compiled.Agent.Model.Headers}})
	require.NoError(t, err)
	send := func(ctx context.Context) error {
		for _, err := range llm.GenerateContent(ctx, &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hello", genai.RoleUser)}}, false) {
			if err != nil {
				return err
			}
		}
		return nil
	}
	require.NoError(t, send(t.Context()))
	outside := <-received
	require.Equal(t, "assistant", outside.Get(apia2a.ModelAgentHeader))
	require.Empty(t, outside.Values(apia2a.UserHeader))
	require.Empty(t, outside.Values(apia2a.ModelSessionHeader))

	agent, err := adkagent.New(adkagent.Config{Name: "metered", Run: func(ic adkagent.InvocationContext) iter.Seq2[*adksession.Event, error] {
		return func(yield func(*adksession.Event, error) bool) {
			if err := send(ic); err != nil {
				yield(nil, err)
				return
			}
			event := adksession.NewEvent(ic, ic.InvocationID())
			event.Author = ic.Agent().Name()
			event.LLMResponse = model.LLMResponse{Content: genai.NewContentFromText("done", genai.RoleModel)}
			yield(event, nil)
		}
	}})
	require.NoError(t, err)
	executor, err := NewKAgentExecutor(KAgentExecutorConfig{AppName: "app", SessionService: adksession.InMemoryService(), Logger: slog.New(slog.DiscardHandler), RunnerConfig: runner.Config{AppName: "app", Agent: agent}})
	require.NoError(t, err)
	ctx, _ := a2asrv.NewCallContext(t.Context(), a2asrv.NewServiceParams(map[string][]string{apia2a.ModelSessionHeader: {"routed-session"}, apia2a.UserHeader: {"opaque-visitor"}, "x-user-id": {"opaque-owner"}, apia2a.ReportingUsernameHeader: {"visitor@example.test"}}))
	message := a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart("hello"))
	message.ContextID = "public-conversation"
	for _, err := range executor.Execute(ctx, &a2asrv.ExecutorContext{ContextID: message.ContextID, TaskID: a2atype.NewTaskID(), Message: message}) {
		require.NoError(t, err)
	}
	select {
	case headers := <-received:
		require.Equal(t, []string{"routed-session"}, headers.Values(apia2a.ModelSessionHeader))
		require.Equal(t, []string{"visitor@example.test"}, headers.Values(apia2a.UserHeader))
		require.Equal(t, []string{"assistant"}, headers.Values(apia2a.ModelAgentHeader))
		require.Equal(t, []string{"team"}, headers.Values(apia2a.ModelAgentNamespaceHeader))
		require.Equal(t, []string{"Bearer test-provider-key"}, headers.Values("Authorization"))
		require.Empty(t, headers.Values(apia2a.ReportingUsernameHeader))
	default:
		t.Fatal("model endpoint received no request")
	}
}
