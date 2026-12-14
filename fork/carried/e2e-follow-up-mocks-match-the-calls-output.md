---
id: e2e-follow-up-mocks-match-the-calls-output
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'test(e2e): Claude and chat-completions follow-up mocks match the call''s output'
upstream:
  outcome: to-file
  refs: []
  exit: file on mockllm
depends_on: []
verified: 2026-12-14
---
# test(e2e): Claude and chat-completions follow-up mocks match the call's output

## Change

`test(e2e): Claude and chat-completions follow-up mocks match the call's output`

## Reason

mockllm (v0.1.0 on kagent v1.0.1) compares a Claude `tool_result` by its `tool_use_id` alone, so a tool call Claude rejected still completed its turn, the blind spot that hid why the Codex sandbox turn ran no git. The e2e mock server answers a Claude `tool_result` mock only for a result that is not an error and contains the mock's `content`, and every Claude tool-result mock names the output it expects. `TestToolCallMocksRefuseARejectedCall` sends each mock file's rejections (Claude's `tool_use_error`, the Go ADK's unknown tool and failed command) and requires that none is answered. The chat-completions markers of the 1.x commit are not carried: kagent v1.0.1's Go ADK bash tool reports a failed command as `Error: command failed with exit code N` and its output, without quoting the command, so no rejection carries a follow-up's marker

## History

to file — the Claude match belongs in kagent-dev/mockllm's Anthropic matcher, which takes a `tool_result`'s content as it takes a text block's; the markers follow with it
- 2026-12-14: re-seated on kagent v1.0.1's e2e mocks: `startMockLLMConfig` serves the filtered routes, the Claude tool-result mocks added since (`invoke_egress_skill.json`, `invoke_mounted_skills.json`, `invoke_native_ask_user.json`) name their output, and the Go ADK rejections follow v1.0.1's messages. `TestToolCallMocksRefuseARejectedCall` and `TestAnthropicToolResultMockAnswersTheOutput` pass locally (the first fails on the nine Claude calls without the filter); the mocks' run in the cluster is compile-only until the e2e lane runs
