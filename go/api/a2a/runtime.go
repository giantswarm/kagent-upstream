package a2a

// RuntimeIdentityPath is projected by Substrate and rebound on restore. It is
// routing metadata, not an authentication credential.
const RuntimeIdentityPath = "/run/kagent/identity/name"

// DispatchHeader carries the gateway's attempt fence to the runtime TaskStore.
const DispatchHeader = "x-kagent-dispatch-id"

const (
	ModelAgentHeader          = "x-kagent-agent"
	ModelAgentNamespaceHeader = "x-kagent-agent-namespace"
)

// WorkingDirectoryHeader carries the directory the turn works in, which the
// controller's gateway forwards to the runtime on every turn: the session's own
// directory of its workspace volume, or a directory of its durable /data
// without one. A runtime resolves it per turn, never at boot, since a runtime
// restored from a snapshot predates the session's mounts.
const WorkingDirectoryHeader = "x-kagent-working-directory"
