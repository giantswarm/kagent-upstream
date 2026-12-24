---
id: session-a-shared-turn-needs-the-senders
fork: kagent
theme: writable-shares
category: bugfix
status: carried
commits:
  - 'fix(session): a shared turn needs the sender''s own right to get the Agent'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3189, kagent-dev/kagent#3299]
  exit: 'leaves with the writable share of a2agateway-run-a-turn-a-share: upstream''s shares are read-only and send no turn'
depends_on: [a2agateway-run-a-turn-a-share]
verified: 2026-12-24
---
# fix(session): a shared turn needs the sender's own right to get the Agent

## Change

`fix(session): a shared turn needs the sender's own right to get the Agent`: a turn or a reply sent through a writable share is refused unless its sender may `get` the Agent themselves.

## Reason

A share gives access to a conversation, not to its Agent. The 1.x line checked the sender of a shared turn against the Agent; the re-seat of the writable share on v1.0.1 lost the check, so a person without access to an Agent could run turns on it through a share. It is fork-only because upstream has no writable share (kagent-dev/kagent#3189).

The owner of a Session is not checked again: upstream lets an owner go on with a Session after losing access to its Agent (kagent-dev/kagent#3299), and the line keeps that.

## History

- 2026-12-24: found by the upgrade run in agentlab, where a Slack collaborator without access to the Agent got an answer in a shared thread.
