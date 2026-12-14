// Package procutil exposes the process and private-file helpers the built-in
// Harness runtimes share, so a BYO Harness image built outside this module
// handles its child process and its private files the same way.
package procutil

import (
	"os"
	"os/exec"

	"github.com/kagent-dev/kagent/go/harness/internal/utils"
)

// BoundedBuffer retains a limited prefix of process output while reporting
// every write as consumed.
type BoundedBuffer = utils.BoundedBuffer

// NewBoundedBuffer returns an empty buffer that retains the first limit bytes.
func NewBoundedBuffer(limit int) *BoundedBuffer {
	return utils.NewBoundedBuffer(limit)
}

// EnsurePrivateDir creates path when necessary, rejects symlinks and
// non-directories, and enforces owner-only permissions.
func EnsurePrivateDir(path string) error {
	return utils.EnsurePrivateDir(path)
}

// ReplacePrivateFile atomically replaces path with contents readable only by
// its owner.
func ReplacePrivateFile(path string, contents []byte) error {
	return utils.ReplacePrivateFile(path, contents)
}

// ConfigureProcessGroup starts command in its own process group, so
// TerminateProcessGroup reaches every process it spawns.
func ConfigureProcessGroup(command *exec.Cmd) {
	utils.ConfigureProcessGroup(command)
}

// TerminateProcessGroup sends SIGTERM to the process group of process.
func TerminateProcessGroup(process *os.Process) error {
	return utils.TerminateProcessGroup(process)
}

// KillProcessGroup sends SIGKILL to the process group of process.
func KillProcessGroup(process *os.Process) error {
	return utils.KillProcessGroup(process)
}
