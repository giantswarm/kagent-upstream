package a2a

import (
	"context"
	"testing"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/stretchr/testify/require"

	apia2a "github.com/kagent-dev/kagent/go/api/a2a"
	"github.com/kagent-dev/kagent/go/harness/runtime"
	"github.com/kagent-dev/kagent/go/pkg/tracing"
)

func TestCallTokenCountsSplitsReasoningOutOfOutput(t *testing.T) {
	require.Equal(t, apia2a.TokenCounts{
		InputTokens: 1000, CachedInputTokens: 800, OutputTokens: 150, ReasoningTokens: 50, TotalTokens: 1200,
	}, callTokenCounts(runtime.ModelCall{InputTokens: 1000, CacheReadTokens: 800, OutputTokens: 200, ReasoningOutputTokens: 50}))
}

func TestTaskUsageCoversTheTaskLifetime(t *testing.T) {
	earlier := a2atype.NewStatusUpdateEvent(testTaskInfo, a2atype.TaskStateInputRequired, nil)
	first := newTaskUsage(nil)
	first.add(runtime.ModelCall{RequestModel: "claude-sonnet-4-6", InputTokens: 100, OutputTokens: 10})
	first.stamp(earlier)

	second := newTaskUsage(&a2atype.Task{Metadata: earlier.Metadata})
	second.add(runtime.ModelCall{RequestModel: "claude-sonnet-4-6", ResponseModel: "claude-sonnet-4-6-20260101", InputTokens: 200, OutputTokens: 20})
	second.add(runtime.ModelCall{UsageOnly: true, OutputTokens: 5})
	final := second.stamp(a2atype.NewStatusUpdateEvent(testTaskInfo, a2atype.TaskStateCompleted, nil))

	usage, ok := apia2a.UsageFromMetadata(final.Metadata)
	require.True(t, ok)
	require.Equal(t, apia2a.TokenCounts{InputTokens: 300, OutputTokens: 35, TotalTokens: 335}, usage.TokenCounts)
	require.Equal(t, []apia2a.ModelUsage{
		{Model: "claude-sonnet-4-6", TokenCounts: apia2a.TokenCounts{InputTokens: 100, OutputTokens: 10, TotalTokens: 110}},
		{Model: "claude-sonnet-4-6-20260101", TokenCounts: apia2a.TokenCounts{InputTokens: 200, OutputTokens: 20, TotalTokens: 220}},
	}, usage.Models)
}

func TestTaskUsageStampsNothingWithoutTokens(t *testing.T) {
	event := newTaskUsage(nil).stamp(a2atype.NewStatusUpdateEvent(testTaskInfo, a2atype.TaskStateCompleted, nil))
	_, ok := apia2a.UsageFromMetadata(event.Metadata)
	require.False(t, ok)
}

func TestExecuteReportsTheTurnsUsageOnItsFinalStatus(t *testing.T) {
	executor, err := New(fakeRunner{run: func(_ context.Context, _ runtime.Turn, sink runtime.EventSink) (runtime.Outcome, error) {
		sink.ModelCall(runtime.ModelCall{InputTokens: 120, CacheReadTokens: 100, OutputTokens: 30})
		return runtime.Outcome{}, nil
	}}, &fakeContinuation{}, tracing.RuntimeTelemetry{Model: "gpt-5"})
	require.NoError(t, err)
	events, errs := collect(executor.Execute(t.Context(), requestContext("task-1", "hello")))
	require.Empty(t, errs)
	final := events[len(events)-1].(*a2atype.TaskStatusUpdateEvent)
	require.Equal(t, a2atype.TaskStateCompleted, final.Status.State)
	usage, ok := apia2a.UsageFromMetadata(final.Metadata)
	require.True(t, ok)
	require.Equal(t, apia2a.TokenCounts{InputTokens: 120, CachedInputTokens: 100, OutputTokens: 30, TotalTokens: 150}, usage.TokenCounts)
	require.Equal(t, "gpt-5", usage.Models[0].Model)
}

var testTaskInfo = a2atype.TaskInfo{TaskID: "task-1", ContextID: testContextID}
