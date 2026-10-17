package e2e_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	kagentenv "github.com/kagent-dev/kagent/go/core/pkg/env"
)

// fakeMCPTasks answers the polls of retryLostMCPTurn: each invocation's task
// reports the statuses in its row, the last one for as long as it is polled.
type fakeMCPTasks struct {
	turns     [][]string
	invoked   int
	cancelled []string
	lost      []string
}

func (f *fakeMCPTasks) invoke() string {
	f.invoked++
	return fmt.Sprintf("task-%d", f.invoked)
}

func (f *fakeMCPTasks) poll(handle, want string, timeout time.Duration) (map[string]any, string, error) {
	var turn int
	if _, err := fmt.Sscanf(handle, "task-%d", &turn); err != nil {
		return nil, "", err
	}
	statuses := f.turns[turn-1]
	if handle == f.lastCancelled() {
		statuses = []string{"cancelled"}
	}
	last := statuses[len(statuses)-1]
	if last == want {
		return map[string]any{"status": last, "handle": handle}, last, nil
	}
	return nil, last, fmt.Errorf("MCP tasks/get of task %s: waited %s for status %q; last seen: status %q: %w", handle, timeout, want, last, context.DeadlineExceeded)
}

func (f *fakeMCPTasks) cancel(handle string) error {
	f.cancelled = append(f.cancelled, handle)
	return nil
}

func (f *fakeMCPTasks) lastCancelled() string {
	if len(f.cancelled) == 0 {
		return ""
	}
	return f.cancelled[len(f.cancelled)-1]
}

func (f *fakeMCPTasks) run() (map[string]any, error) {
	_, result, err := retryLostMCPTurn(time.Minute, "completed", f.invoke, f.poll, f.cancel, func(handle string) { f.lost = append(f.lost, handle) })
	return result, err
}

func TestRetryLostMCPTurn(t *testing.T) {
	t.Parallel()
	t.Run("Given a turn that completes, when it is run, assert that it is invoked once and never cancelled", func(t *testing.T) {
		t.Parallel()
		tasks := &fakeMCPTasks{turns: [][]string{{"working", "completed"}}}
		result, err := tasks.run()
		require.NoError(t, err)
		require.Equal(t, "task-1", result["handle"])
		require.Equal(t, 1, tasks.invoked)
		require.Empty(t, tasks.cancelled)
	})
	t.Run("Given a turn lost in working, when it is run, assert that it is cancelled and invoked once more", func(t *testing.T) {
		t.Parallel()
		tasks := &fakeMCPTasks{turns: [][]string{{"working"}, {"completed"}}}
		result, err := tasks.run()
		require.NoError(t, err)
		require.Equal(t, "task-2", result["handle"])
		require.Equal(t, 2, tasks.invoked)
		require.Equal(t, []string{"task-1"}, tasks.cancelled)
		require.Equal(t, []string{"task-1"}, tasks.lost)
	})
	t.Run("Given two turns lost in working, when they are run, assert that the second fails without another resend", func(t *testing.T) {
		t.Parallel()
		tasks := &fakeMCPTasks{turns: [][]string{{"working"}, {"working"}}}
		_, err := tasks.run()
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Equal(t, 2, tasks.invoked)
		require.Equal(t, []string{"task-1"}, tasks.cancelled)
	})
	for _, status := range []string{"submitted", "failed", "input_required"} {
		t.Run("Given a task last seen "+status+", when it is run, assert that it fails and is not resent", func(t *testing.T) {
			t.Parallel()
			tasks := &fakeMCPTasks{turns: [][]string{{status}, {"completed"}}}
			_, err := tasks.run()
			require.Error(t, err)
			require.Equal(t, 1, tasks.invoked)
			require.Empty(t, tasks.cancelled)
		})
	}
}

func TestLostTurnProofError(t *testing.T) {
	t.Parallel()
	t.Run("Given a resent turn on the gVisor lane, when its proof is judged, assert that it fails naming both tasks", func(t *testing.T) {
		t.Parallel()
		err := lostTurnProofError("gvisor", "task-1", "task-2", "completed")
		require.ErrorContains(t, err, "task-1")
		require.ErrorContains(t, err, "task-2")
		require.ErrorContains(t, err, "not a clean gVisor proof")
	})
	t.Run("Given a resent turn on the microvm lane, when its proof is judged, assert that it stands", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, lostTurnProofError("microvm", "task-1", "task-2", "completed"))
	})
}

func TestE2ESandboxClassDefaultsToGVisor(t *testing.T) {
	t.Setenv(kagentenv.E2EKindSandboxClass.Name(), "")
	require.Equal(t, "gvisor", e2eSandboxClass())
}
