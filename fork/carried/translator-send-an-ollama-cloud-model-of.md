---
id: translator-send-an-ollama-cloud-model-of
fork: kagent
theme: credential-injection
category: bugfix
status: carried
commits:
  - 'fix(translator): send an Ollama Cloud model of the Python runtime to api.ollama.com'
upstream:
  outcome: to-file
  refs: []
  exit: 'an upstream issue, then the pull request; drop when release/v1.0.x or its successor writes OLLAMA_API_BASE for a cloud model'
depends_on: []
verified: 2026-12-11
---
# fix(translator): send an Ollama Cloud model of the Python runtime to api.ollama.com

## Change

`fix(translator): send an Ollama Cloud model of the Python runtime to api.ollama.com`

## Reason

the compiler leaves `OLLAMA_API_BASE` unset for a cloud model so that the runtime routes it, and only the Go runtime routes (`models.OllamaReachesCloud`): the Python runtime falls back to `http://localhost:11434` and sends a cloud model to the local daemon. The compiler now writes the cloud endpoint whenever `OllamaReachesCloud` routes there; the Ollama SDK sends `OLLAMA_API_KEY`, the gateway placeholder, as the Bearer `Authorization` the egress gateway replaces. GA `ef9b671e` has the same gap (`go/core/internal/translator/adkconfig/model.go`, `python/packages/kagent-adk/src/kagent/adk/models/_ollama.py`).

## History

2026-12-11: split out of `test(e2e): prove the egress credential contract through the gateway for every client kind` (consumed `7422672839`, where the squash merge carried it as a second commit) so that it has its own upstream exit. Translator, Go model and Python client unit tests pass on the GA base.
