---
id: codex-a-persons-chatgpt-login-as
fork: kagent
theme: credential-injection
category: feature
status: carried
commits:
  - 'feat(codex): accept a keyless OpenAI model with a baseUrl'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#2739, giantswarm/muster#1639, agent-substrate/substrate#2541]
  exit: "upstream codex accepts a keyless OpenAI model with a baseUrl"
depends_on: [api-scope-an-egresspolicy-credential-to, egress-support-external-credential-providers-for]
verified: 2026-12-14
---
# feat(codex): a person's ChatGPT login as a codex model

## Change

`feat(codex): accept a keyless OpenAI model with a baseUrl`: the Codex compiler accepts an OpenAI ModelConfig (`apiFormat: responses`) with a non-empty `openAI.baseUrl` and no `apiKeySecret`, `actorJwt` or `tokenPassthrough`. Codex requires a key, so it gets the credential placeholder (`translator.CredentialPlaceholder`) as `OPENAI_API_KEY`; the revision binds no credential of its own, and an EgressPolicy on the baseUrl origin sets `Authorization` at the egress gateway. Without a baseUrl the key stays required, the Go ADK's rule for a keyless OpenAI model (kagent-dev/kagent#2739). An OpenAI ModelConfig with an API key compiles as before.

## Reason

A person's ChatGPT login is a codex model with `openAI.baseUrl: https://chatgpt.com/backend-api/codex` and no key, plus an EgressPolicy on `https://chatgpt.com` whose authentication is `credentialProvider` (muster's `chatgptDeviceCode` provider, giantswarm/muster#1639, which refreshes the person's own login once across replicas, outside the sandbox, and serves it only to a Session bound to that person) with `prefix: "Bearer "` and `pathPrefix: /backend-api/codex/`. kagent stores no login and names no person: muster resolves the person from the Actor's identity. The 1.x `openAI.credentialType: chatgptOAuth` field and the installation Session-provider entries are not carried. The keyless model is a small upstream pull request candidate; the provider and the path scope come from `egress-support-external-credential-providers-for` and `api-scope-an-egresspolicy-credential-to`.

## History


new with this change.

2026-10-22, decided on internal issue 38652, comment 6340015449: class 3 platform for the binding, class 6 for the path scope; the path prefix `/backend-api/codex/` keeps a person's account-wide ChatGPT token off the rest of chatgpt.com, so this row is a second consumer of the path_prefix family and its 2026-11-17 fallback is a re-decision, not a drop (the ChatGPT case is to be added to agent-substrate/substrate#2541); destination the platform compiler (theme T9's binary); first step the compiler; test the Codex translator's ChatGPT cases and the lab's ChatGPT proof; depends on themes T6 and T9; re-check 2026-11-17; owner Quentin.
- 2026-12-08: the shared-subscription Secret mode and kagent's login refresher leave the line (the re-pin's decision on ChatGPT logins): muster's `chatgptDeviceCode` provider App (giantswarm/muster#1639, muster 5.51.0 and later) holds and refreshes the person's own login outside the sandbox and releases it only to a Session bound to that person. This row keeps the person's own login, off by default (no installation provider entry, no login), and takes over the `openAI.credentialType: chatgptOAuth` field and the Codex backend wiring it was built on
- 2026-12-14: re-seated on kagent v1.0.1 as the keyless codex model; the person's login is an EgressPolicy with `credentialProvider` under a destination override matching its path (kagent-dev/kagent#3967 backport and the line's path-scope row). `feat(codex): a person's ChatGPT login as a codex model` (the `openAI.credentialType: chatgptOAuth` field, the Codex ChatGPT backend wiring and the Session providers without an audience) is dropped; `feat(egress): compile path-scoped credential replacements` moves to `api-scope-an-egresspolicy-credential-to`
- 2026-12-18: an upgrade from 1.x converts a `credentialType: chatgptOAuth` ModelConfig to the keyless codex model (`crds-convert-the-lines-1-x-api-kagent-dev`) and drops the 1.x Session provider's binding from converted runtime revisions (`migrations-convert-a-line-1-x-database-to-the`, `000007`); the person's login then comes from the Agent's EgressPolicy
