---
id: helm-keep-database-postgres-urlfile-beside
fork: kagent
theme: compat-migrations
category: compat
status: carried
commits:
  - 'fix(helm): keep database.postgres.urlFile beside connectionStringSecretRef'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3160]
  exit: 'agent-platform renders the owner and read/write connection Secret references and roles of kagent-dev/kagent#3160 on every installation; then the commit drops at the re-pin'
  class: 3
  destination: 'giantswarm/agent-platform helm/agent-platform/templates/_helpers.tpl'
  first_step: 'render ownerConnectionStringSecretRef, readWriteConnectionStringSecretRef and config.database.{owner,readWrite}.role, and remove urlFile from the examples, validators and CI values (giantswarm/agent-platform)'
  source: 'giantswarm @ e01a9d960'
  test: 'agent-platform render tests and verify-kagent-database.py; a lab upgrade that reaches the controller through the Secret path'
  recheck: 'the agent-platform release that renders the Secret references'
  owner: unassigned
  draft: ''
  decision: 'issuecomment-6301319662, amended issuecomment-6339634309'
  couplings: [compat-migrations]
  open_question: ''
depends_on: []
verified: 2026-12-08
---
# fix(helm): keep database.postgres.urlFile beside connectionStringSecretRef

## Change

`fix(helm): keep database.postgres.urlFile beside connectionStringSecretRef`

## Reason

upstream's re-pinned chart (kagent-dev/kagent#2708) removed `database.postgres.urlFile` and reads the connection string only from the Secret of `connectionStringSecretRef`, assuming `role` (default `kagent_owner`) on every connection; the agent-platform meta chart hands kagent its CloudNativePG app Secret's `uri` as a mounted file through `urlFile`, so the line's controller exited with "KAGENT_POSTGRES_DATABASE_URL is required" and the upgrade, and the rollback past a moved Substrate, failed (giantswarm/kagent-upstream#464). With `urlFile` set the chart renders `KAGENT_POSTGRES_DATABASE_URL_FILE` and no Secret reference, the controller reads the URL from that file (it wins over `KAGENT_POSTGRES_DATABASE_URL`; an unreadable or empty file is an error, never a fall back), and an unset `role` assumes none, since the URL's user owns the tables as before the re-pin; an explicit `role` (or `""`) applies in both paths. Proven by the chart's render tests of both value shapes and the controller's unit test of the file path. Retired once giantswarm/agent-platform#977 (the meta chart wiring `connectionStringSecretRef` and `role`) has rolled out everywhere

## History

fork-only: upstream removed `urlFile` on purpose for the Secret reference; a compatibility carry for this line's consumer

2026-10-21: decided in the fork-reduction review of the compat-migrations theme: platform (class 3): agent-platform renders the owner and read/write Secret references and roles of kagent-dev/kagent#3160 instead of urlFile, proven on a lab installation before the re-pin, and the commit drops at it.

2026-10-22: amended in the fork-reduction review of the compat-migrations theme: the conversion re-pin is the first past Substrate GA (fallback 2026-11-24), with one conversion written then against the frozen format; whether it runs as a one-shot agent-platform Job or as fork code for that one re-pin is decided then.

dropped at the re-pin onto kagent v1.0.1 (`release/v1.0.x@558e3d7`), upstream provides it: kagent-dev/kagent#3160 b42a6c53a: config.database.owner/readWrite (helm/kagent/values.yaml:170-172). The next landed re-pin removes this file
- 2026-12-08: back to carried at the re-pin onto `release/v1.0.x@ef9b671e` (the re-pin's row review), partial: config.database.owner/readWrite (kagent-dev/kagent#3160) covers the logins; the role "none" mode remains, its values migrate to the login's own role; to re-seat on v1.0.1
