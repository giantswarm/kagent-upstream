---
id: harness-keep-mcp-tools-in-claude-codes-first
fork: kagent
theme: harness-variety
category: bugfix
status: carried
commits:
  - "fix(harness): keep MCP tools in Claude Code's first request behind a custom base URL"
upstream:
  outcome: to-file
  refs: []
  exit: "file on kagent-dev/kagent once upstream's Claude Code pin (2.1.285 on main) moves to 2.1.304 or later, where its Claude MCP e2e cases fail the same way; drops when upstream sets a tool search default for a custom base URL"
depends_on: []
verified: 2026-12-23
---
# fix(harness): keep MCP tools in Claude Code's first request behind a custom base URL

## Change

`fix(harness): keep MCP tools in Claude Code's first request behind a custom base URL`: the Claude adapter sets `ENABLE_TOOL_SEARCH=false` when `ANTHROPIC_BASE_URL` is set and the Harness environment does not set the variable. Without a custom base URL Claude Code keeps its own default.

## Reason

Claude Code 2.1.304 turned tool search on by default behind a custom `ANTHROPIC_BASE_URL`. The first model request then lists no MCP tool, only `ToolSearch`, and the endpoint must support tool references for the model to reach the others. Claude Code retries without tool search only when the endpoint answers 400 or 422, so a gateway or model server that ignores the feature leaves the agent without its MCP tools. Against the same mock endpoint, 2.1.285 lists and calls the MCP tool, 2.1.311 does not, and 2.1.311 with `ENABLE_TOOL_SEARCH=false` does. The Claude MCP e2e cases failed on the 2.1.311 bump for this reason.

## History

new with this change.
