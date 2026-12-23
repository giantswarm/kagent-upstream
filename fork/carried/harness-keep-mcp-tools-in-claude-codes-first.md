---
id: harness-keep-mcp-tools-in-claude-codes-first
fork: kagent
theme: harness-variety
category: bugfix
status: carried
commits:
  - 'chore(deps): update dependency claude-code to v2.1.311'
  - 'fix(harness): defer the MCP tools of Claude Code only in large tool sets'
upstream:
  outcome: to-file
  refs: [vllm-project/vllm#67963]
  exit: 'the model servers we run support tool references or reject them with a 400 or 422 (vllm-project/vllm#67963 is released and our vLLM images carry it): delete the default, so Claude Code follows its own. Until then, file on kagent-dev/kagent once its Claude Code pin (2.1.285 on main) reaches 2.1.304; the row also drops when upstream sets a tool search default for a custom base URL'
depends_on: []
verified: 2026-12-23
---
# fix(harness): defer the MCP tools of Claude Code only in large tool sets

## Change

The Claude adapter sets `ENABLE_TOOL_SEARCH=auto` when `ANTHROPIC_BASE_URL` is set and the Harness environment does not set the variable. The MCP tools are in the first model request while the deferrable tools stay under 10% of the context window, and tool search defers them above that. Without a custom base URL Claude Code keeps its own default, which defers them all.

## Reason

Claude Code 2.1.304 turned tool search on by default behind a custom `ANTHROPIC_BASE_URL`. The first model request then lists no MCP tool, only `ToolSearch`, and the endpoint must support tool references for the model to reach the others. Claude Code retries without tool search only when the endpoint answers 400 or 422. A vLLM chat template that does not render tool references can drop them and answer 200, so the agent loses its MCP tools without an error.

The threshold keeps small tool sets off that path and still saves context for large ones. Claude Code counts its own deferrable tools too, about 5% of a 200k window, which leaves about 5% for the MCP tools: the upper end of the 1% to 5% the MCP client guidance suggests. On 2.1.357, `auto:5` deferred a single small MCP tool. An agent above the threshold on such a model server is still exposed until the exit.

## History

The 2.1.311 bump (giantswarm/kagent-upstream#920) set `ENABLE_TOOL_SEARCH=false`; the threshold replaces it.
