# ADR-0005: One projected skill loads its guides, with no copies in projects

**Status**: accepted

**Date**: 2026-12-09

Extends [ADR-0001](0001-restart-lds.md).

## Context

lds-old copies its maintenance workflows into each project, and the
copies drift. Three adoptions carry
`maintenance/{audit,refine,sync,update}.md`. Their copies of `refine.md`
are 189, 507 and 533 lines.

## Decision

Mechanics go to the CLI, and judgment goes to one projected skill with
guides loaded at the time of use. lds puts no copies in projects.

| lds-old workflow | New home |
| --- | --- |
| `audit.md`, `audit/audit-ongoing.md`, `audit/common-audit.md` | `lds check`. `audit-ongoing.md` is in effect its specification. |
| `audit/audit-migration.md` | `lds shape validate` ([shape route](../specs/shape-route.md)) and the parity check ([ADR-0004](0004-reviewed-manifest-and-mechanical-extract.md)) |
| `update.md` and `sync.md` | One skill mode, **drift**. Its trigger is a known change or a sweep. It finds the authoritative doc, edits it, then cascades. |
| `refine.md` | Skill mode **refine** (placement, duplication, ADR coverage, clarity). Thresholds and required headings go to `check`. |
| `create.md` | Skill mode **create**: classify, check conflicts, run `lds new`, cross-link, update related docs |
| `migrate-to-two-track.md` phases 6–8 | Skill mode **accuracy**: re-read user pages against real behavior |

The skill also has the **setup** mode (the `init` interview) and the
**shape** mode (draft the manifest, then reshape).

- `lds install <harness>` projects **one `lds` skill**. It has a short
  router and loads each mode's guide on demand with
  `lds asset guide/<mode>.md`.
- That call resolves project, then user, then embedded
  ([ADR-0002](0002-embedded-templates-and-manifest.md)). A project
  overrides a guide with `.lds/assets/guide/<mode>.md`, and the export
  manifest tracks the file. A project cannot change the projected skill
  itself, because toolsmith C5.5 says project assets "MUST NOT affect …
  install".
- `check` reports existing
  `engineering/maintenance/{audit,refine,sync,update}.md` copies as
  replaced by the skill. A human removes them. Project-specific files,
  such as a `releasing.md` in one adoption, stay.
- From day one, the skill text names no harness-specific feature. It uses
  only `lds …` commands and guides loaded with `lds asset`.

## Consequences

### Positive

- The maintenance guides do not drift, because projects hold no copies.
- The harness ports ([roadmap](../product/roadmap.md)) need no skill
  rewrite.

### Negative

- A project cannot change the projected skill itself. It can only
  override a guide.
- A human must remove the old maintenance copies from each project.

### Neutral

- Project-specific files stay.
