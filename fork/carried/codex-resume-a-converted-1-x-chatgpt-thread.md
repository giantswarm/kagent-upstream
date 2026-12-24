---
id: codex-resume-a-converted-1-x-chatgpt-thread
fork: kagent
theme: compat-migrations
category: compat
status: carried
commits:
  - 'fix(codex): resume a converted 1.x ChatGPT thread under its saved provider'
  - 'fix(codex): resume a thread without naming a provider'
upstream:
  outcome: fork-only
  refs: []
  exit: 'leaves once no Session created on the 1.x line on a ChatGPT Codex-backend ModelConfig is left on any installation: the check below lists nothing everywhere'
depends_on: [codex-a-persons-chatgpt-login-as, crds-convert-the-lines-1-x-api-kagent-dev]
verified: 2026-12-18
---
# fix(codex): resume a converted 1.x ChatGPT thread under its saved provider

## Change

`fix(codex): resume a converted 1.x ChatGPT thread under its saved provider`: when the OpenAI provider's `baseUrl` is the ChatGPT Codex backend (`https://chatgpt.com/backend-api/codex`), the codex adapter also declares the provider `kagent-chatgpt` in `model_providers`, with the same settings as `kagent-openai`. `model_provider` stays `kagent-openai`, so a thread started on 2.x is saved under upstream's name. `thread/resume` names no provider: Codex then resumes a thread under the one it saved, and refuses any other.

## Reason

The 1.x codex harness named a person's ChatGPT login `kagent-chatgpt`; the 1.x to 2.x conversion turns that ModelConfig into a keyless OpenAI model, which the adapter names `kagent-openai`. Codex saves the provider name in every thread (the rollout's `session_meta` and the state database's `threads.model_provider`) and resolves a resumed thread's provider from the configuration by that name only; a `thread/resume` that selects another provider cannot change it (codex app-server README, rust-v0.174.0). Without the declaration a converted ChatGPT Session fails every turn with `modelProviderNotConfigured`. Rewriting codex's private thread storage during the conversion was rejected: it couples the conversion to codex's file and database layout.

## Removal check

Run on each installation, after its 2.x upgrade, with `<cutover>` the time the kagent 2.x migration ran there and `<ns>/<name>` every ModelConfig whose `openAI.baseUrl` is the ChatGPT Codex backend (`kubectl get modelconfigs.api.kagent.dev -A -o json | jq -r '.items[] | select((.spec.openAI.baseUrl // "" | rtrimstr("/")) == "https://chatgpt.com/backend-api/codex") | "\(.metadata.namespace)/\(.metadata.name)"'`). Session ids are UUIDv7, so the first 48 bits are the creation time in milliseconds:

```sql
SELECT s.id, ri.state
FROM kagent.session s
JOIN kagent.runtime_instance ri ON ri.id = s.id
JOIN kagent.runtime_revision rr ON rr.revision = ri.prepared_revision
WHERE ri.state <> 'RUNTIME_STATE_DELETED'
  AND rr.source_snapshot->'inputs' @> '[{"kind":"ModelConfig","name":"<ns>/<name>"}]'
  AND ('x' || lpad(substr(replace(s.id::text, '-', ''), 1, 12), 16, '0'))::bit(64)::bigint
      < extract(epoch FROM timestamptz '<cutover>') * 1000;
```

An empty result on every installation removes this row.

## History

- 2026-12-18: found by the 1.x to 2.x upgrade rerun in agentlab: a 1.x ChatGPT Session kept across the upgrade failed `codex thread/resume` with `This chat uses model provider “kagent-chatgpt”, which is no longer configured`.
- 2026-12-24: the declaration alone was not enough: `thread/resume` still sent `modelProvider: kagent-openai`, and Codex 0.180 refuses a provider other than the saved one, so every turn of a converted ChatGPT Session failed. The resume no longer sends the field. Kept at the re-pin onto kagent 1.1.1, which still sends it.
