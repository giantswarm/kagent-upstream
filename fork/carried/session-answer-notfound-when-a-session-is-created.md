---
id: session-answer-notfound-when-a-session-is-created
fork: kagent
theme: session-lifecycle
category: bugfix
status: carried
commits:
  - 'fix(session): answer NotFound when a Session is created for a missing or deleted Agent'
  - 'chore(e2e): wait for a deleted Agent''s own NotFound'
upstream:
  outcome: to-file
  refs: []
  exit: 'class 5 upstream PR from branch upstream/deleted-agent-not-found (two DCO-signed commits on kagent-dev/kagent main 22f04933): opened by a person, then linked here. Exit: merged; the re-pin past it keeps only the two toolset sites and the reader merge below. Re-check: 2026-12-16'
depends_on: [session-refuse-a-share-on-a-session-whose-harness-runs-code, sessions-mount-the-tool-images-a]
verified: 2026-12-11
---
# fix(session): answer NotFound when a Session is created for a missing or deleted Agent

## Change

`fix(session): answer NotFound when a Session is created for a missing or deleted Agent`

## Reason

`CreateSession` answered `FailedPrecondition` "Agent does not have a ready prepared revision" for an Agent that does not exist, for an Agent that was deleted and whose definition the controller retired, and for an Agent that exists but has no ready revision yet. Only the last can change if the caller waits: a client that maps `FailedPrecondition` to a conflict and retries it retried a deleted Agent forever and could not say that the Agent is gone. When the store finds no ready revision, the session service now reads the Agent: a missing Agent, or one with a deletion timestamp, answers `NotFound` "Agent <namespace>/<name> not found"; an Agent that exists keeps `FailedPrecondition`; a failed read keeps `FailedPrecondition` and logs a warning. The read happens only on that failure path. The line answers the same at its three sites: `Create`, and the two places a Session with tool images meets the store first (the Agent's latest revision and the toolset's reservation). The window between the Agent's delete and the controller's retire of its definition stays: a start in it still runs on the last revision, and the deleted-Agent sweep removes such a Session later

Two parts are the line's, not upstream's. The two toolset sites exist only on the line (`feat(sessions): mount the tool images a session is created with`). And the line reads the Agent through the reader its Harness checks already use, the manager's cache, as a typed Agent, so the read starts no second informer; upstream reads the Agent's metadata through the API reader. The cache can lag both ways: an Agent created moments ago that the cache has not seen yet answers `NotFound` until it has, where before it answered `FailedPrecondition`; and a deleted Agent whose definition the controller (from its own informers) retired before the cache saw the delete answers `FailedPrecondition` until the cache sees it. A failed read never reaches the new read on the line: the Harness check reads the same Agent first and answers `Unavailable`

## History

to file — prepared in the fork: branch `upstream/deleted-agent-not-found` (two commits on kagent-dev/kagent `main` at `22f04933`, DCO-signed, no fork references: the session service's optional `WithAgentReader`, wired with `manager.GetAPIReader()`, and the metadata read the agent identity service does for a gone Agent); no upstream issue or pull request found for "ready prepared revision", "deleted agent session" or "CreateSession" (2026-12-02). At the re-pin onto an upstream `main` that has it, upstream's `WithAgentReader` and the line's (added by the share check) are one option: keep one, keep the line's cached reader for the Harness checks, and keep the toolset sites

The GA create path checks the Agent after a missing ordinary revision, a missing toolset base or a lost toolset reservation. The deletion e2e waits for the Agent-specific NotFound.
