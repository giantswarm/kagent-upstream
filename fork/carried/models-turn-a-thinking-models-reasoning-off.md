---
id: models-turn-a-thinking-models-reasoning-off
fork: kagent
theme: providers-vertex
category: feature
status: carried
commits:
  - 'feat(models): turn a thinking model''s reasoning off on Ollama'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#2989]
  exit: 'file against #2989'
depends_on: []
verified: 2026-12-10
---
# feat(models): turn a thinking model's reasoning off on Ollama

## Change

`feat(models): turn a thinking model's reasoning off on Ollama`

## Reason

the platform's model-manager wires every managed Ollama model as a native `provider: Ollama` ModelConfig, and a model with Ollama's thinking capability (Qwen3.5, Qwen3, Granite 4.2) thinks before every answer unless the request says `think: false`, which the provider never sent: on a CPU an agent turn paid 1.5–2k thinking tokens a call, and `qwen3.5:2b` wrote its whole final answer into `message.thinking` with an empty `content`, which the runtime does not read, so the agent replied with nothing (giantswarm/agentlab#246). `spec.ollama.think` (optional bool; unset sends no field and keeps Ollama's default) is sent as the chat request's top-level `think` by the Go and the Python runtime; the UI's model form offers it as a default/On/Off choice and sends a boolean. The Go provider now builds the request once for the streaming and the non-streaming path

## History

to file — prepared branch `upstream/ollama-think`; kagent-dev/kagent#2989 (open issue, 2026-09-28) asks for `think` and `keep_alive` on OllamaConfig: the branch is the fix, offered there

2026-12-10, re-seated at the re-pin onto release/v1.0.x: v1.0.1 has no `think` on OllamaConfig and compiles the runtime config to protobuf, so the switch rides `ADKOllama.think` at line field 10001 (upstream assigns its own number when the field lands there). The Python runtime reads it with `optional_field`; the UI's boolean control sits beside v1.0.1's enum parameter controls. The 1.x CR conversion keeps `spec.ollama.think` as it is, since the field is back on the CRD.
