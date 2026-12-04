package a2a

import (
	"context"
	"encoding/base64"
	"fmt"
	"iter"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/stretchr/testify/require"
	adkagent "google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/kagent-dev/kagent/go/pkg/credential"
)

func TestKAgentExecutorExpiryAndFreshCredentialContinueConversation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		turns := 0
		agent, err := adkagent.New(adkagent.Config{
			Name: "expiry-agent",
			Run: func(invocation adkagent.InvocationContext) iter.Seq2[*adksession.Event, error] {
				return func(yield func(*adksession.Event, error) bool) {
					turns++
					if turns == 1 {
						<-invocation.Done()
						yield(nil, invocation.Err())
						return
					}
					require.NoError(t, invocation.Err())
					require.Equal(t, "conversation", invocation.Session().ID())
					require.GreaterOrEqual(t, invocation.Session().Events().Len(), 2)
					require.Equal(t, "remember this", invocation.Session().Events().At(0).Content.Parts[0].Text)
					event := adksession.NewEvent(invocation, invocation.InvocationID())
					event.Author = invocation.Agent().Name()
					event.LLMResponse = model.LLMResponse{Content: genai.NewContentFromText("continued", genai.RoleModel)}
					yield(event, nil)
				}
			},
		})
		require.NoError(t, err)
		flushes := 0
		executor, err := NewKAgentExecutor(KAgentExecutorConfig{
			AppName: "app", SessionService: adksession.InMemoryService(), Logger: slog.New(slog.DiscardHandler),
			RunnerConfig: runner.Config{AppName: "app", Agent: agent}, CallerCredentialRequired: true,
			Flush: func(context.Context) error { flushes++; return nil },
		})
		require.NoError(t, err)
		request := &a2asrv.ExecutorContext{TaskID: a2atype.NewTaskID(), ContextID: "conversation", Message: a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart("remember this"))}
		var last *a2atype.TaskStatusUpdateEvent
		for event, err := range executor.Execute(credentialContext(t, time.Now().Add(time.Minute)), request) {
			require.NoError(t, err)
			if update, ok := event.(*a2atype.TaskStatusUpdateEvent); ok {
				last = update
			}
		}
		require.NotNil(t, last)
		require.Equal(t, a2atype.TaskStateFailed, last.Status.State)
		require.Equal(t, credential.ErrExpired.Error(), last.Status.Message.Parts[0].Text())
		require.Equal(t, 1, flushes)
		request.TaskID = a2atype.NewTaskID()
		request.Message = a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart("continue"))
		for event, err := range executor.Execute(credentialContext(t, time.Now().Add(time.Hour)), request) {
			require.NoError(t, err)
			if update, ok := event.(*a2atype.TaskStatusUpdateEvent); ok {
				last = update
			}
		}
		require.Equal(t, a2atype.TaskStateCompleted, last.Status.State)
		require.Equal(t, 2, turns)
	})
}

func TestKAgentExecutorExpiredCredential(t *testing.T) {
	t.Run("Given caller credential forwarding, when an expired bearer starts a turn, assert that the agent is not invoked", func(t *testing.T) {
		builtin := &recordingExecutor{}
		executor := &KAgentExecutor{builtin: builtin, callerCredentialRequired: true, logger: slog.New(slog.DiscardHandler)}
		request := &a2asrv.ExecutorContext{TaskID: a2atype.NewTaskID(), ContextID: "conversation", Message: a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart("hello"))}
		events := 0
		for event, err := range executor.Execute(credentialContext(t, time.Now().Add(-time.Minute)), request) {
			require.NoError(t, err)
			require.Equal(t, a2atype.TaskStateFailed, event.(*a2atype.TaskStatusUpdateEvent).Status.State)
			events++
		}
		require.Equal(t, 1, events)
		require.Nil(t, builtin.message)
	})
	t.Run("Given no caller credential forwarding, when an expired bearer starts a turn, assert that execution proceeds", func(t *testing.T) {
		builtin := &recordingExecutor{}
		executor := &KAgentExecutor{builtin: builtin, logger: slog.New(slog.DiscardHandler)}
		request := &a2asrv.ExecutorContext{TaskID: a2atype.NewTaskID(), ContextID: "conversation", Message: a2atype.NewMessage(a2atype.MessageRoleUser, a2atype.NewTextPart("hello"))}
		for event, err := range executor.Execute(credentialContext(t, time.Now().Add(-time.Minute)), request) {
			require.NoError(t, err)
			require.Equal(t, a2atype.TaskStateWorking, event.(*a2atype.TaskStatusUpdateEvent).Status.State)
		}
		require.NotNil(t, builtin.message)
	})
}

func credentialContext(t *testing.T, expiry time.Time) context.Context {
	t.Helper()
	payload := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, expiry.Unix()))
	ctx, _ := a2asrv.NewCallContext(t.Context(), a2asrv.NewServiceParams(map[string][]string{
		"Authorization": {"Bearer e30." + payload + ".signature"},
	}))
	return ctx
}
