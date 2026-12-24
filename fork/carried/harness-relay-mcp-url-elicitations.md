---
id: harness-relay-mcp-url-elicitations
fork: kagent
theme: harness-variety
category: feature
status: carried
commits:
  - 'feat(harness): park an MCP URL elicitation as auth-required'
  - 'fix(codex): turn on MCP 2026-07-28, which relays sign-in links'
upstream:
  outcome: open
  refs: [kagent-dev/kagent#3499, kagent-dev/kagent#3501, kagent-dev/kagent#3886, kagent-dev/kagent#3500, kagent-dev/kagent#3884, giantswarm/kagent-upstream#973]
  exit: 'drops at the re-pin onto a release/v1.0.x head or a v1.1 release carrying kagent-dev/kagent#3884, #3501 and #3886'
  recheck: '2026-12-21, then each re-pin'
  owner: QuentinBisson
depends_on: [harness-relay-mcp-url-elicitations-to-the-person]
verified: 2026-12-14
---
# feat(harness): relay MCP URL elicitations to the person

## Change

`feat(harness): park an MCP URL elicitation as auth-required`, `feat(harness): relay Claude Code's MCP URL elicitations to the person`, `feat(harness): relay Codex's MCP URL elicitations to the person`, `feat(adk): relay nested MCP URL elicitations safely`

The harness commits are the Claude and Codex relays of kagent-dev/kagent#3501 as of `7c8e3daa1^` (`59104821f` to `e1cffecd2`), on the contract of `harness-relay-mcp-url-elicitations-to-the-person` (kagent-dev/kagent#3500 and #3884, backported). The nested relay is kagent-dev/kagent#3886 (`88d89044d`, `15e262810`): the remote A2A tool relays a child's URL elicitation with `nested` correlation, the status text names the configured subagent, leaves out the server's message and warns of an internationalized host, and a child request that cannot be relayed cancels the child's task.

## Reason

An MCP server that needs the person to open a URL, such as an MCP gateway's sign-in link for a backend the person has not connected, answers a tool call with a URL mode elicitation (`-32042` on MCP 2025-11-25, an `input_required` result on 2026-07-28) to a client that declares `elicitation.url`. Claude Code and Codex declare it, and the runtimes dropped it: the Claude driver closed stdin after the prompt and ignored `control_request` lines, the Codex driver declined every elicitation of an MCP server (and Codex fails a `-32042` call on the MCP revision it speaks by default), and the Go ADK runtime declared no elicitation at all. The link then never reached the person.

The Go ADK runtime's relay and the A2A contract (`url_elicitation_request` / `url_elicitation_response` of the HITL extension, parked as `auth-required`) are upstream's, picked in `harness-relay-mcp-url-elicitations-to-the-person`. What this row adds is the harness side and the nested relay. The shared harness runtime parks a `runtime.URLElicitationRequest` the same way. The Claude driver answers Claude Code's `Elicitation` hook with `cancel`, keeps the request, stops the turn before another tool runs, and resumes the session with `--resume` after the person's answer. The Codex driver interrupts the turn on App Server's `mcpServer/elicitation/request` of mode `url` and calls the saved tool again after `accept`, echoing the server's `requestState` for a call made by its own MCP client. The Go ADK's remote A2A tool relays a child agent's request instead of failing the parent's call. A form mode elicitation is declined everywhere, since what the person typed would reach the model's context.

## History

Proven against the pinned Claude Code 2.1.303 and Codex 0.164.0 with `KAGENT_CLAUDE_BINARY` and `KAGENT_CODEX_BINARY` integration tests (a fake model, an MCP server answering on both revisions).

The first release parked the request as `auth-required`. a2a-go ends a streamed execution only on a terminal state or `input-required`, so the stream stayed open until the client's deadline; agentlab's sign-in proof showed it on the Go ADK runtime. The request is now parked as `input-required`, the state of the extension's other requests.

The Go ADK runtime put the URL in the status text of an A2A caller that had not activated the HITL extension, where a calling agent's model read it; named the server by the name it reported about itself, so a server could pose as another; and failed a sub-agent's URL elicitation in the parent instead of relaying it (giantswarm/kagent-upstream#973). The sign-in tool now fails the call for such a caller without the URL, the Go ADK's remote A2A tool relays a child's request as a `url_elicitation_request` with `nested` correlation (and cancels the child's task when its own caller cannot be shown the URL, or when the child's request cannot be relayed), the server is named by its configured entry (`name` on the ADK's MCP server configuration: the RemoteMCPServer's name or the `mcp.json` key), and no runtime's status text carries the URL or the server's message.

The status text keeps the URL for a client that activated the HITL extension, as kagent-dev/kagent#3500 does: the kagent UI activates it and renders only the text of a URL elicitation, so the link is its only way to it. Unlike #3500, the text leaves out the server's `message` (MCP 2026-07-28: a client should not render a URL as clickable outside `url`, and the kagent UI renders the text as Markdown with autolinks) and warns when the URL's host is an internationalized name, naming its ASCII form; the URL acceptance is unchanged, byte for byte the same as #3500's.

The status text of a request relayed from a child agent names the subagent as the parent configured it, not the server the child reported, and the sign-in tool's confirmation hint, which becomes status text when the pause holds other calls, leaves out the server's message too.

A runtime refuses a URL that is not https, or http on a loopback host, or that carries user info, as kagent-dev/kagent#3500 does with `ValidateElicitationURL`: an MCP server's elicitation with such a URL is declined, and a child agent's is not relayed. The harness runtime composes the status text the Go ADK's way, from the shared `URLElicitationText`, and answers a URL elicitation with `cancel` for a caller that did not activate the HITL extension instead of sending it the URL.

The fork-only pieces beyond kagent-dev/kagent#3500 (still open) are `URLElicitationRequest.Nested` and the nested resume, the exported `URLElicitationText` that the harness shares, the remote A2A tool relay of a child's URL elicitation with its cancel paths, and the harness loop that answers `cancel` for a caller without the HITL extension. The Python ADK's remote A2A tool does not relay a child's URL elicitation and does not cancel the child's task: it fails the call as a request without a valid HITL payload, a known gap of the Python parent.

2026-12-14, re-seated for the re-pin onto kagent v1.0.1: kagent-dev/kagent#3500 merged (`214d34da8`) and #3884 (`e06480c3b`) publishes a single URL elicitation pause as `auth-required` with a2a-go `51ce24fba`, which ends the execution when `Execute` returns; both are picked in `harness-relay-mcp-url-elicitations-to-the-person`. The line's 1.x commits are replaced by the heads of the open pull requests. Two later parts of kagent-dev/kagent#3501 are not carried: `7c8e3daa1` (`fix(a2a): classify URL elicitations as required input`) moves every emitter back to `input-required`, against the `auth-required` that upstream merged in #3884; and `09803f0db` with its follow-ups `6008cb418`, `ddade995a` and `21f68b76e` replace the Elicitation hook and the App Server callback with a harness-owned MCP client that runs every root MCP call (Claude Code 2.1.341 `tool.run` mods, Codex `turn/start.toolOutput`, go-sdk v1.9.1), which conflicts with the line's MCP forwarder, Claude Code pin and Codex approval modes.

2026-12-22: the `KAGENT_CLAUDE_BINARY` and `KAGENT_CODEX_BINARY` integration tests named above were not carried at the 2026-12-08 re-pin; the drivers' unit tests (`go/harness/claude/internal/driver`, `go/harness/codex`) cover the relay, so a Claude Code or Codex pin bump is no longer run against the real binaries in CI.

2026-12-24: the Codex adapter's `mcp_2026_07_28` feature is back. Codex relays an MCP server's URL elicitation only on MCP 2026-07-28 and fails a call answered with `-32042`; the re-pin onto v1.0.1 had left the feature out, so a Codex agent showed an error in place of the sign-in link. kagent-dev/kagent#3501 and kagent 1.1.1 do not set it either.
