---
id: codex-keep-skill-descriptions-in-the
fork: kagent
theme: harness-variety
category: bugfix
status: carried
commits:
  - "fix(codex): keep skill descriptions in the model's skill catalog"
upstream:
  outcome: to-file
  refs: [openai/codex#65812, openai/codex#67374]
  exit: "file on kagent-dev/kagent once upstream's Codex pin (0.161.0 on main and release/v1.0.x) moves past 0.176.0, where its TestOCISkillsSurviveSuspension fails the same way; drops when upstream sets the feature or openai/codex#67374 makes Codex keep descriptions by default"
depends_on: []
verified: 2026-12-22
---
# fix(codex): keep skill descriptions in the model's skill catalog

## Change

`fix(codex): keep skill descriptions in the model's skill catalog`: the Codex adapter writes `omit_skill_descriptions = false` under `[features]` in the generated `config.toml`, so the skill catalog in the model's developer message lists each skill with its description, as Codex did before 0.176.0. The adapter test asserts the generated value, and the pinned-binary test asserts that `codex features list` reports the feature disabled.

## Reason

Codex 0.176.0 turned `omit_skill_descriptions` on by default (openai/codex#65812): the catalog carries each skill's name and file path only. An Agent's skills are chosen by the model from that catalog without the person naming them, so a catalog without descriptions leaves relevant skills unread (openai/codex#67374, open, labelled `bug`: 0 of 2 runs read the relevant skill with the default, 2 of 2 with descriptions). Upstream's `TestOCISkillsSurviveSuspension` asserts each mounted skill's description reaches the model and failed on the candidate with Codex 0.179.0 (`skill must be advertised to the model`); upstream pins Codex 0.161.0 and has not met the default yet.

## History

new with this change.
