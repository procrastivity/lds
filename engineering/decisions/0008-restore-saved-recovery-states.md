# ADR-0008: Restore explicitly selected saved recovery states

**Status**: accepted

**Date**: 2026-12-11

Extends [ADR-0001](0001-restart-lds.md) and
[ADR-0002](0002-embedded-templates-and-manifest.md) to explicit saved-state
recovery. For restoration only, this decision replaces their restriction
that only the template-update verb can replace page content. The other
rules stay in effect. The accepted ADRs remain unchanged.

## Context

Template updates save recovery data before replacing pages. An operation
can stop after replacing a page but before updating its manifest entry.
Manual recovery can restore the previous state or complete the saved
update, but it requires matching page bytes and individual manifest entries.

Beau selected both restore directions, individual targets and explicit
whole-batch selection. Force must retain displaced state before replacing
newer edits or recreating a missing file or entry. Recovery must record
prior absence so that recreation can be undone.

ADR-0001 assigns mechanics to the CLI and keeps Git as the review
boundary. ADR-0001 and ADR-0002 also reserve page replacement for the
explicit template-update verb. A separate restore command needs a narrow
exception to that boundary. It must not become another way to resolve
and apply changed templates.

## Decision

Allow an explicit restore command to apply a selected saved file state
and only its matching manifest entry. Require selection of saved targets
or a named whole batch, and a rollback or completion direction. Never
choose recovery data from recency or infer a moved destination.

Rollback selects the saved original state. Completion selects the saved
intended result, including merged output when present. Restore does not
resolve a current template, render a new result or run another merge.
Keep the original source bundle intact and preserve unrelated entries.

Classify file and entry state independently. Repair known partial states
and leave an already-selected state unchanged. Refuse newer or unrecorded
missing state unless force first saves the displaced state durably.
Record file and entry absence independently. A restore can remove a
component only when the selected saved state explicitly records absence.
This permits recovery to undo forced recreation without inventing content.

Every changed restore target gets new recovery data before application,
including when force is not needed. Retain the actual displaced state,
the selected destination and required raw bases. Recovery from this
restore must not depend on the original source bundle remaining present.
[ADR-0006](0006-retain-override-bases.md) continues to govern raw bases.

Preflight the entire selection before writes. Refusal and preview write
no files, entries, bases or bundles. Force cannot bypass path safety or
invent missing source snapshots. A recovery-retention failure leaves the
target files and entries untouched. Once application starts, report
partial results without claiming a batch filesystem transaction.

Git remains the review boundary. Restore needs no clean worktree, typed
confirmation or terminal-only approval. This exception does not allow
`init`, `new`, export, checks or index upkeep to replace page content.
Those commands keep their existing mechanical-edit permissions. This
exception does not permit automatic restore, bundle deletion or base collection.

The [restore specification](../specs/recovery-restore.md) defines the
proposed commands, state classification and recovery representation.
Command spelling, metadata layout and coordination remain specification
work. Raw-export restore support requires its separate format integration.
This decision does not accept those details or authorize implementation.

## Consequences

### Positive

- The CLI can repair saved page and entry states without fresh rendering.
- Forced replacement preserves newer edits and independent component absence.
- Unrelated manifest entries and the original source bundle remain intact.

### Negative

- Another explicit command can replace existing page content.
- Each changed restore retains more recovery data and required bases.
- Filesystem failures can leave partial state that needs read-back and repair.

### Neutral

- The skill still chooses intent. The CLI applies the selected saved state.
- Manifest baselines retain their recorded meaning, including for edited pages.
- This decision supports [BDS-333](https://linear.app/beausimensen/issue/BDS-333).
  Specification acceptance and implementation remain separate.
