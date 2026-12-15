# Recovery cleanup

**Date**: 2026-12-11

**Status**: draft

## Overview

This draft specifies [BDS-334](https://linear.app/beausimensen/issue/BDS-334).
It removes explicitly selected recovery data. It does not implement a
cleanup command or authorize deletion of any current bundle.

The shipped [template update](template-update.md) never deletes bundles.
[ADR-0006](../decisions/0006-retain-override-bases.md) also prohibits
automatic base removal. This draft leaves both automatic behaviors disabled.
Deleting bundles and deleting raw bases remain separate operations.

## Accepted policy

Beau selected these rules:

- Select bundles or batches explicitly.
- Do not use an age filter, expiry or background deletion.
- Refuse incomplete or unverified recovery data by default.
- Allow explicit force to discard that selected data with a warning.

Force never bypasses path safety, broadens the selection or removes bases.
Current page content does not prove that saved edits are disposable.
Ordinary later edits also do not prove that an older update failed.

## Proposed command

```sh
lds recovery remove <batch>/<target>... --scope project|user [--dry-run] [--force] [--json]
lds recovery remove --batch <batch> --scope project|user [--dry-run] [--force] [--json]
```

These names and flags are engineering proposals. Require explicit scope
and selection. Project scope also accepts `--project-root`. User scope
rejects that flag and works outside a project. No command selects the
latest batch, all batches, or data older than a date.

Project recovery lives below `.lds/updates/`. User recovery lives below
`<user-root>/updates/`, beside its manifest and bases. The user root is
`$XDG_CONFIG_HOME/lds`, or `~/.config/lds`. This placement is accepted in
the [asset update policy](asset-update.md#accepted-policy).
Git does not take in project recovery, because `.lds/.gitignore` keeps
`.lds/updates/` out of git. So cleanup removes data that only this clone
holds.

## Behavior

### Preflight reports the recovery options being discarded

Resolve selectors below the owning recovery root without following
symlinks. Reject traversal, special files and paths outside the selection.
Deduplicate selectors and sort them by batch and target number. Refuse
overlapping target and whole-batch selection rather than hiding duplicates.

Read all selected bundles before deleting anything. Use the
[recovery format](recovery-restore.md#data-schema) to identify their
operation, scope, target paths and required payloads. Report which
rollback and completion snapshots will be lost. When verification fails,
report what is known and label the rest unknown.

Complete legacy bundles have the five shipped files. Merge bundles add
`merged.md` and operation metadata. Restore bundles can record independent
file and entry absence. Validate [raw export bundles](asset-update.md#raw-export-bundles)
by their operation, scope, paths and entries. A shared parent directory
does not prove compatibility.

The following cases require force:

- Required snapshots are missing or their hashes disagree.
- Metadata is unreadable or uses an unsupported format.
- The selected recovery state otherwise cannot be verified.

Force permits deleting an explicitly selected safe directory even when
its recovery contents cannot be interpreted. It does not follow symlinks
inside that directory. Unsafe paths and active operations still refuse.
Do not infer that an operation is active merely because its last result
is unknown. Use the shared coordination protocol instead.

If any selected item refuses, write nothing. Dry-run applies the same
checks and writes no deletion markers, metadata or directories. A normal
explicit invocation needs no interactive confirmation or clean worktree.

### Apply deletion without breaking neighboring bundles

Use [scope coordination](recovery-restore.md#scope-coordination-protects-references)
from preflight through final sync. Recheck selected directory identities
and bytes before deleting. Force cannot remove recovery still in use by
a participating update or restore.

For a whole batch, remove only that selected batch tree. For individual
targets in a new-format batch, update its operation index to preserve
every unselected target and payload reference. Remove and sync the
`complete` marker before changing payloads. Remove selected payloads,
atomically replace the reduced `operation.yaml`, then publish and sync a
new matching `complete` marker. An interruption leaves an incomplete
index, which must block base cleanup until resolved.

Do not renumber retained targets or reuse a batch identifier. Remove an
empty batch directory after its final target is gone. Preserve diagnostic
identity in the result. Sync the surviving parent directories.

Stop on a deletion or sync error. Report each selected target as removed,
remaining or unknown after read-back. A later invocation can explicitly
select the remaining incomplete data with force. Do not claim a batch
transaction or automatically retry a partially completed deletion.

The command never changes pages, current manifest entries, raw bases,
live overrides, embedded history or unselected recovery bundles. New
restore bundles are self-contained, so removing their older source bundle
does not invalidate them.

## Data schema

Use the shared [operation metadata](recovery-restore.md#new-operations-identify-all-targets-before-replacement).
Partial target removal keeps the surviving records and their original
numbers. No separate cleanup history or expiry record is proposed.

Success JSON has `schemaVersion: 1`, `scope`, `root`, `dryRun` and
`targets`. Each result contains its selector, verification state,
discarded recovery directions and status. Status is `would-remove`,
`removed` or `absent`. An already absent explicitly named selection is
an idempotent no-op. Do not substitute another bundle for it.

## Error handling

| Condition | Proposed code and exit |
| --- | --- |
| Invalid selection or flags | Usage, 2 |
| Unsafe or unverified selection without applicable force | `refusal.recovery-remove`, 3 |
| Busy scope or observed change | `refusal.recovery-busy` or `refusal.recovery-conflict`, 3 |
| Deletion or metadata update fails | `internal.recovery-remove-incomplete`, 4 |

Errors keep stdout empty and use the standard envelope. They report
remaining files and lost recovery options, without claiming that a failed
unlink or directory sync left every file unchanged.

## Acceptance cases

- Removing one target keeps its neighboring target and metadata readable.
- Removing one batch preserves another batch, even when both name the same page.
- Incomplete data refuses without force and can be explicitly discarded with force.
- A selected unsafe path refuses even with force and leaves all selections untouched.
- Preview creates no files and removes no metadata.
- Five-file, merged-result, restore-absence and raw-export bundles keep distinct meanings.
- User cleanup works outside a project without reading project recovery data.
- A participating active restore prevents concurrent removal of its source bundle.
- Partial deletion reports surviving files. Base cleanup refuses uncertain references.
- No invocation deletes retained bases, even after the last referencing bundle disappears.

## Open questions

No product policy is unresolved. Command names and index-update mechanics
are draft engineering choices. The shared coordination mechanism must be
validated before destructive cleanup ships. [Base cleanup](base-cleanup.md)
may run later, but it must reread all remaining references independently.
