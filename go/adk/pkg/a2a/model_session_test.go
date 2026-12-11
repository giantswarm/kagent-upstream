// Copyright 2026 The kagent Authors
// SPDX-License-Identifier: Apache-2.0

package a2a

import (
	"context"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/stretchr/testify/require"
	adkagent "google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/kagent-dev/kagent/go/adk/pkg/models"
	apia2a "github.com/kagent-dev/kagent/go/api/a2a"
)

func TestModelCallReportsOnlyTheRoutedSession(t *testing.T) {
	received := make(chan []string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.Header.Values(apia2a.ModelSessionHeader)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := models.BuildHTTPClient(models.TransportConfig{Headers: map[string]string{apia2a.ModelSessionHeader: "configured-session"}})
	require.NoError(t, err)
	send := func(ctx context.Context) error {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, nil)
		if err != nil {
			return err
		}
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		return response.Body.Close()
	}
	require.NoError(t, send(t.Context()))
	require.Empty(t, <-received)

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
	ctx, _ := a2asrv.NewCallContext(t.Context(), a2asrv.NewServiceParams(map[string][]string{apia2a.ModelSessionHeader: {"routed-session"}}))
	message := a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart("hello"))
	message.ContextID = "public-conversation"
	for _, err := range executor.Execute(ctx, &a2asrv.ExecutorContext{ContextID: message.ContextID, TaskID: a2atype.NewTaskID(), Message: message}) {
		require.NoError(t, err)
	}
	select {
	case headers := <-received:
		require.Equal(t, []string{"routed-session"}, headers)
	default:
		t.Fatal("model endpoint received no request")
	}
}
