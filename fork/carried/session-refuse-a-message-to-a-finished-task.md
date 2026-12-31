---
id: session-refuse-a-message-to-a-finished-task
fork: kagent
theme: session-lifecycle
category: bugfix
status: carried
commits:
  - 'fix(session): refuse a message to a finished task before its Actor wakes'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3860, giantswarm/kagent-upstream#1050]
  exit: 'to file: the same check as a kagent-dev/kagent pull request, once its text is reviewed. Exit: that pull request is on the pin. kagent-dev/kagent#3860 alone does not end this row: it suspends an idle Actor after `idleTimeout`, 300s by default, so a refused message still wakes the Actor and holds a worker until then'
depends_on: []
verified: 2026-12-31
---
# fix(session): refuse a message to a finished task before its Actor wakes

## Change

`fix(session): refuse a message to a finished task before its Actor wakes`

## Reason

the gateway resumed a Session's Actor before anything read the task a message names. The runtime then refused a message to a finished task, and nothing suspended the Actor again, because a suspend follows a saved turn only. The Actor kept its worker, and in a namespace with one worker the next conversation was refused with "no worker has room for the actor" (giantswarm/kagent-upstream#1050). `PrepareSend` now reads the task's state before it reserves the dispatch and answers the runtime's own error, `UnsupportedOperation`

## History

- 2026-12-31: added on kagent v1.0.3, for 2.0
