---
id: harness-relay-mcp-url-elicitations-to-the-person
fork: kagent
theme: harness-variety
category: pin
status: carried
commits:
  - 'feat(harness): relay MCP URL elicitations to the person as input-required'
  - 'feat(harness): pause MCP URL elicitations as `auth-required`'
upstream:
  outcome: merged
  refs: [kagent-dev/kagent#3500, kagent-dev/kagent#3884]
  exit: 'drops by patch id at the re-pin onto a release/v1.0.x head or a release that contains 214d34da8 and e06480c3b'
depends_on: []
verified: 2026-12-14
---
# feat(harness): pause MCP URL elicitations as auth-required

## Change

`cherry-pick -x` of two upstream commits onto kagent v1.0.1: `feat(harness): relay MCP URL elicitations to the person as input-required` (kagent-dev/kagent#3500, `214d34da8`) and `` feat(harness): pause MCP URL elicitations as `auth-required` `` (kagent-dev/kagent#3884, `e06480c3b`).

## Reason

The Go ADK runtime declares `elicitation.url` on each MCP client and turns a URL elicitation during a tool call into a pause the person answers (#3500). #3884 publishes a pause on a single URL elicitation as A2A `auth-required`, answers a plain reply to it as a decline, presents it to an MCP tasks client as an `input_required` task with one URL-mode input request, and renders it in the UI. The Claude and Codex relays and the nested relay of `harness-relay-mcp-url-elicitations` build on this contract.

#3884 pins `github.com/a2aproject/a2a-go/v2` to `v2.9.1-0.20261201104143-51ce24fbaeea` (a2aproject/a2a-go#625: an execution ends when `Execute` returns, so a turn paused at `auth-required` closes its stream); the backport takes the same pin, moving the line from a2a-go v2.7.0. The backport puts the UI hunks on the `chat/` files that upstream later renamed to `conversation/`, keeps the line's usage stamp on the harness's CANCELED event, drops adk-go 2.9's model `Capabilities` from the Go ADK resume test, and adjusts the taskstore test of a cancel before native start to the CANCELED boundary #3884 adds to `Execute`. The adk config protobuf's Python output was regenerated.

## History

2026-12-14: picked for the re-pin onto kagent v1.0.1.
