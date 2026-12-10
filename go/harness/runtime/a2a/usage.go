package a2a

import (
	"cmp"
	"slices"
	"strings"
	"sync"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"

	apia2a "github.com/kagent-dev/kagent/go/api/a2a"
	"github.com/kagent-dev/kagent/go/harness/runtime"
)

// taskUsage sums the model usage of one A2A task for the usage extension
// (apia2a.UsageExtensionURI), as the Go ADK runtime reports it. Each segment
// seeds it from the stored task, whose metadata a2a-go merged from the last
// final status, so the total covers the task's whole lifetime across
// input-required pauses and runtime restarts. A cancel request reads it while
// the execution it interrupts is still adding to it.
type taskUsage struct {
	mu     sync.Mutex
	total  apia2a.TokenCounts
	models map[string]apia2a.TokenCounts
}

func newTaskUsage(stored *a2atype.Task) *taskUsage {
	usage := &taskUsage{}
	if stored == nil {
		return usage
	}
	prior, ok := apia2a.UsageFromMetadata(stored.Metadata)
	if !ok {
		return usage
	}
	usage.total = prior.TokenCounts
	for _, model := range prior.Models {
		if model.Model != "" {
			usage.addModel(model.Model, model.TokenCounts)
		}
	}
	return usage
}

// callTokenCounts maps a harness model call onto the extension's counts.
// A call's InputTokens includes its cached reads, and its OutputTokens
// includes its reasoning, which the extension counts apart.
func callTokenCounts(call runtime.ModelCall) apia2a.TokenCounts {
	reasoning := min(call.ReasoningOutputTokens, call.OutputTokens)
	return apia2a.TokenCounts{
		InputTokens:       call.InputTokens,
		OutputTokens:      call.OutputTokens - reasoning,
		ReasoningTokens:   reasoning,
		CachedInputTokens: call.CacheReadTokens,
		TotalTokens:       call.InputTokens + call.OutputTokens,
	}
}

func (u *taskUsage) add(call runtime.ModelCall) {
	if u == nil {
		return
	}
	counts := callTokenCounts(call)
	if counts.IsZero() {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.total = u.total.Add(counts)
	if model := cmp.Or(call.ResponseModel, call.RequestModel); model != "" {
		u.addModel(model, counts)
	}
}

func (u *taskUsage) addModel(model string, counts apia2a.TokenCounts) {
	if u.models == nil {
		u.models = map[string]apia2a.TokenCounts{}
	}
	u.models[model] = u.models[model].Add(counts)
}

// stamp writes the task's usage onto a final status update. A task that has
// counted nothing carries no usage.
func (u *taskUsage) stamp(event *a2atype.TaskStatusUpdateEvent) *a2atype.TaskStatusUpdateEvent {
	if u == nil || event == nil {
		return event
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.total.IsZero() {
		return event
	}
	usage := apia2a.Usage{TokenCounts: u.total}
	for model, counts := range u.models {
		usage.Models = append(usage.Models, apia2a.ModelUsage{Model: model, TokenCounts: counts})
	}
	slices.SortFunc(usage.Models, func(a, b apia2a.ModelUsage) int { return strings.Compare(a.Model, b.Model) })
	if event.Metadata == nil {
		event.Metadata = map[string]any{}
	}
	// Encoding a struct of integers cannot fail.
	_ = apia2a.AttachUsage(event.Metadata, usage)
	return event
}
