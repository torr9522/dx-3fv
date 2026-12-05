# DX3FV-0088: Close the v1.0.12 documentation context

## Problem

The public repository had complete historical Issues and release evidence, but
several current-state documents still described Schema 12, an old installer
default, RC build examples, a four-node recovery topology, or an obsolete
production-access prohibition. A new maintainer could read individually valid
historical records and mistake them for the current `v1.0.12` baseline.

Some nonhistorical DX-3FV documents also contained environment-specific
endpoints and a local credential path. Those values do not belong in a public
current-state guide even though no credential value was present.

## Resolution

- Add root `CURRENT_BASELINE.md` as the mandatory new-session entry point.
- Verify the current product tag/commit, installer publication commit, Schema
  15 and installer `v1.0.12` default against GitHub and source.
- Document the three independent forwarding domains, Agent/GOST lifecycle,
  port ownership, automatic health, manual diagnosis, IPv4-only boundary,
  testing and formal release rules.
- Update Schema and migrations from the actual models and ordered migration
  implementation instead of changing only a version label.
- Extend the development and release summaries through Phase 10 and
  `v1.0.12`, while preserving every historical Issue and Release Note.
- Update recovery and testing guides to distinguish the current five logical
  Node roles from retired historical fixtures and to prevent a recovery Panel
  from taking over production Agents.
- Replace public environment details with reserved examples and authorization
  principles. Real production assets remain outside Git.
- Add the baseline to README, AGENTS, contributor guidance and MkDocs
  navigation.

## Scope and compatibility

This Issue changes Markdown, AGENTS files and MkDocs navigation only. It does
not modify Go, React/TypeScript, GOST, migrations, CI, artifacts, production
systems, databases or product version. Schema remains 15 and the stable product
release remains `v1.0.12`.

## Verification

- Check Markdown links and build MkDocs when the local dependency is present.
- Run `git diff --check` and assert that every changed path is documentation.
- Check current version, Schema, installer default and diagnosis rules against
  source and tags.
- Scan the repository and pending diff for credentials and private endpoints.
- After push, have a fresh context read only remote repository documentation
  and answer the project, architecture, development, test and release takeover
  questions.

## Publication and rollback

Focused commit subject: `docs: close v1.0.12 documentation context
(DX3FV-0088)`. Annotated documentation tag:
`docs-v1.0.12-context-closeout`. The tag identifies the exact commit without a
self-referential SHA inside that commit.

Do not create `v1.0.13` or a GitHub Product Release. Rollback is a normal
revert of the documentation commit; no binary, database, Agent or Runtime
rollback is involved.
