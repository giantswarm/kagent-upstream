package a2a

// RuntimeIdentityPath is projected by Substrate and rebound on restore. It is
// routing metadata, not an authentication credential.
const RuntimeIdentityPath = "/run/kagent/identity/name"

// DispatchHeader carries the gateway's attempt fence to the runtime TaskStore.
const DispatchHeader = "x-kagent-dispatch-id"

const (
	ModelAgentHeader          = "x-kagent-agent"
	ModelAgentNamespaceHeader = "x-kagent-agent-namespace"
	// ReportingUsernameHeader carries the mapped human username on the private runtime hop.
	ReportingUsernameHeader = "x-kagent-reporting-username"
)

// ModelSessionHeader identifies the routed Session for model usage reporting.
const ModelSessionHeader = "x-kagent-agent-instance-id"

// WorkingDirectoryHeader carries the directory the turn works in, which the
// controller's gateway forwards to the runtime on every turn: the session's own
// directory of its workspace volume, or a directory of its durable /data
// without one. A runtime resolves it per turn, never at boot, since a runtime
// restored from a snapshot predates the session's mounts.
const WorkingDirectoryHeader = "x-kagent-working-directory"

// MirrorsDirectoryHeader carries the read-only directory of the session's
// workspace volume that holds its bare git mirrors, as
// <owner>/<repository>.git, which the controller's gateway forwards to the
// runtime on every turn of a session that mounts it. A turn without it has no
// mirrors to clone.
const MirrorsDirectoryHeader = "x-kagent-mirrors-directory"

// ChangedRepositoriesHeader carries the repositories, as <owner>/<repository>
// relative to the working directory, whose origin moved since the mirrors'
// last sync, comma-separated, which the controller's gateway forwards on every
// turn of a session with a workspace volume. A runtime fetches exactly these
// before the session's first turn, and again on a later turn those whose fetch
// failed; an absent header fetches nothing. An entry that is not
// <owner>/<repository> (ValidRepository) is reported, never fetched.
const ChangedRepositoriesHeader = "x-kagent-changed-repositories"

// UserHeader carries the person who sent the turn when that is not the
// session's owner, which the controller's gateway forwards to the runtime on a
// turn a writable share of the session authorizes: x-user-id names the owner,
// whose conversation the runtime keys on, and this header the share holder,
// as the gateway authenticated them. A turn without it was sent by the owner.
const UserHeader = "x-kagent-user"
