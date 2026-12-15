# Recovery restore

**Date**: 2026-12-11

**Status**: draft

## Overview

This draft specifies [BDS-333](https://linear.app/beausimensen/issue/BDS-333).
It adds explicit recovery to the shipped [manual procedure](../reference/template-update.md#recover-a-page-without-losing-neighboring-entries).
No restore command is implemented by this change.

It follows [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)
and [ADR-0006](../decisions/0006-retain-override-bases.md). Git remains
the review boundary. Restoration needs no clean worktree or terminal
confirmation. It never replaces unrelated manifest entries.

The accepted restore policy adds an explicit saved-state write surface.
[ADR-0008](../decisions/0008-restore-saved-recovery-states.md)
extends ADR-0001 and ADR-0002's page-write boundary for this purpose.
The extension is accepted. This specification remains a draft. Command
spelling, recovery format and coordination still need review.

## Accepted policy

Beau selected these rules:

- Support rollback and completion of the saved intended update.
- Select individual saved targets or an explicitly named whole batch.
- Refuse newer state by default. Force first saves it in a new bundle.
- Allow forced recreation of missing files or entries. Save their prior absence.

Rollback selects the original page and entry. Completion selects the
saved intended page and entry, without resolving a template again.
Replacement output is `theirs.md`. Merge output is `merged.md`.
The original source bundle stays intact in both directions.

Project bundles are local to the clone, because `.lds/.gitignore` keeps
`.lds/updates/` out of git. A restore on a new clone finds no bundle.
There, git history is the recovery for a committed update.

## Proposed command

```sh
lds recovery restore <batch>/<target>... --to before|after --scope project|user
lds recovery restore --batch <batch> --to before|after --scope project|user
```

Both forms accept `--dry-run`, `--force`, `--json` and `--project-root`.
Require the direction and scope explicitly. Reject `--project-root`
with user scope. Do not select a batch from its age or the latest run.
Deduplicate target selectors, but refuse two selected snapshots for the
same destination. Whole-batch selection cannot combine with target selectors.

The names and flags are engineering proposals. Project scope uses the
selected project's `.lds/`. User scope uses `$XDG_CONFIG_HOME/lds`, or
`~/.config/lds`, and works outside a project.

The [asset update draft](asset-update.md#accepted-policy) records the
accepted recovery roots. This draft defines rendered-page restore.
Raw restore requires separate integration and validation of the proposed
[export paths, entries and snapshots](asset-update.md#raw-export-bundles).

## Behavior

### Validate the entire selection

Resolve selectors only below the selected recovery root. Require safe
directories and regular files without following symlinks. Target paths
are relative to the owning project or user root, never the current directory.
Do not infer moves or search for relocated files.

Validate every selected bundle, entry, hash and required raw base. Verify
the generated baseline from its raw template and recorded variables.
For raw exports, use bytes without placeholder substitution. Preserve
original/proposed asset identities and variables, even when they differ.

Classify file bytes and the matching manifest entry independently. Each
can match before, after, both, neither, or recorded absence. Unrelated
manifest entries do not affect classification. Malformed scope manifests
refuse even with force because their unrelated entries cannot be preserved.

| Current component | Behavior |
| --- | --- |
| Matches selected destination | Leave that component unchanged |
| Matches other saved state | Apply selected destination |
| File and entry match different saved states | Repair each independently |
| Neither saved state | Refuse unless force retains displaced state |
| Missing but neither saved state records absence | Refuse unless force records absence |
| Missing and a saved state records absence | Treat as that known state |

Refuse the entire selection without writes if any target is ineligible.
Dry-run has the same eligibility checks and writes no recovery data.
An already-selected pair is a no-op, including with force.

### Retain displaced state before application

Every changed restore target gets a new recovery bundle, not only forced
targets. Record actual current file/entry state and the selected destination.
Retain all required raw bases and complete every bundle before the first
target changes. A retention failure leaves target files and entries untouched.

The new bundle must be self-contained apart from hash-addressed raw bases.
Restoring it must not require the older source bundle to remain present.
Its before state can contain edited bytes and independent component absence.
Never invent a generated entry to describe unmanaged or absent state.

### Apply the saved state

Recheck file and manifest bytes after retention and before each target.
Replace or remove the selected file component, then replace, add or remove
only its matching entry. Preserve unrelated entries and schema 1.
Deleting a component is permitted only when the selected saved state
explicitly records its absence. This makes forced recreation reversible.

Preserve permission bits when replacing an existing file. A recreated file
uses saved permission bits when available. Legacy bundles do not record
them, so use the existing create-only file mode subject to the process umask.
Do not restore ownership, timestamps, symlinks or special permission bits.

Keep successful targets when a later operation fails. Read back file and
entry state independently. Report before/after/unknown and recovery paths.
A rename or sync error can follow a completed replacement. Do not retry
blindly or promise a batch transaction.

## Data schema

### Legacy bundles remain readable

The shipped format has numbered target directories with five files:
`base.md`, `ours.md`, `theirs.md`, `before.yaml` and `after.yaml`.
The YAML files each hold one schema-1 manifest entry. Check equal paths,
safe rendered-page destinations and reproducible base/theirs hashes.
The legacy format has no independent hash for `ours.md` or saved file mode.
Report those verification limits rather than claiming cryptographic integrity.

A legacy whole-batch selector enumerates existing target directories only.
Numbers can have gaps because current targets do not get bundles. Report
that this cannot prove the completeness of the original invocation.
An incomplete existing target refuses the whole selection, even with force.
Force can preserve newer state, but cannot invent a missing source snapshot.

### New operations identify all targets before replacement

The following format is a shared engineering proposal. It does not change
existing bundles in place.

Keep random 128-bit lowercase hexadecimal batch identifiers and numbered
target directories. New batches have `operation.yaml` at the batch root.
The document has these fields:

| Field | Meaning |
| --- | --- |
| `version` | Recovery format version, initially 1 |
| `scope` | `project` or `user`, checked against selected root |
| `operation` | `template-update`, `template-merge`, `asset-update` or `restore` |
| `targets` | Ordered records of every changed target and its directory |
| `files` | Relative saved-file names and their SHA-256 values |

Each target records its root-relative `path`, `kind` (`rendered` or
`export`), and `before` and `after` component records. The file component
is either `{present: false}` or a record with `present: true`, snapshot
filename, SHA-256 and optional permission bits. The entry component is
either absent or references a one-entry manifest snapshot and its SHA-256.

For updates, the usual before file is `ours.md`. The after file is
`theirs.md`, or `merged.md` for merge mode. Base, ours and theirs retain
their existing meanings. Before/after entries retain their original and
proposed identity and variables. Include every saved payload in `files`.

For restore operations, use `current.bin` and `intended.bin` for present
file components, and `before.yaml` and `after.yaml` for present entries.
Omit a snapshot for an absent component. Entry absence and file absence
are independent. The metadata, not a filename or zero-byte file, records
absence. The optional source selector is diagnostic only, never a dependency.

Write and sync `operation.yaml` exclusively before writing any payload.
It lists planned snapshots and their hashes, computed during preflight.
Then create all target payloads exclusively and sync their directories.
Finally create `complete`, containing the SHA-256 of `operation.yaml`.
Sync that file and the batch and ancestor directories before replacement.

A missing or mismatched `complete` marker identifies an incomplete new
operation. Metadata failure occurs before payload creation, so a partly
written merge cannot masquerade as a complete legacy replacement bundle.
Before completion, planned and surviving entry snapshots protect their
bases. Missing entry snapshots make reachability uncertain.

Readers reject unsupported metadata versions, duplicate paths, unknown
operation kinds, mismatched payload hashes and unsafe payload references.
Hashes detect changes relative to metadata. They do not authenticate an
attacker who rewrites both payloads and metadata. Git remains the trust boundary.

### Scope coordination protects references

Destructive cleanup requires all LDS writers of manifests, bases and
bundles to use one scope-wide coordination protocol. This includes `init`,
`new`, index upkeep, export, both update families and restore. It is not
a capability of the shipped updater.

Engineering proposal: use an exclusive advisory OS lock on the existing
owning metadata directory, held from snapshot reads through final sync.
Readers that promise a stable preview take the same lock without creating
scope files. A busy scope returns `refusal.recovery-busy` without writes.
Locks release on process exit. Cleanup never removes the lock object.
Do not claim protection from older binaries or non-cooperating editors.

TODO: validate directory-lock support and stable directory identity on
Linux and macOS before accepting this mechanism. If unsuitable, specify
a replacement that preserves write-free preview. Do not ship destructive
cleanup with byte rechecks alone. Supporting writers must participate
before cleanup can safely overlap them.

## Errors and output

Proposed success JSON has `schemaVersion: 1`, `scope`, `root`, `to`,
`dryRun` and `targets`. Each target gives its selector, destination path,
file/entry classification and status. Status is `current`, `would-restore`
or `restored`. Changed applied targets name the new recovery location.

| Condition | Proposed code and exit |
| --- | --- |
| Bad selector or direction flags | Usage, 2 |
| Unsafe, unsupported or incomplete source | `refusal.recovery-restore`, 3 |
| Newer or missing state without force | `refusal.recovery-restore`, 3 |
| Busy scope or observed change | `refusal.recovery-busy` or `refusal.recovery-conflict`, 3 |
| New recovery cannot be retained | `internal.restore-recovery`, 4 |
| Application starts and fails | `internal.restore-incomplete`, 4 |

Failures keep stdout empty and use the standard error envelope. Text and
JSON error messages identify component states and recovery locations.

## Acceptance cases

- A proposed page with the original entry can roll back or complete correctly.
- A merged page completes from `merged.md`, even after its live template changes.
- An unrelated edited manifest entry survives both restore directions.
- Newer file bytes refuse without force and survive in forced-restore recovery.
- Missing file only, missing entry only and both absent remain distinct.
- Undoing forced recreation returns the component to absence, not empty content.
- An individual selector leaves neighbors untouched. A whole batch repairs all selected targets.
- One invalid target refuses the selection without even creating recovery directories.
- Missing source payloads refuse with force. Later edits do not weaken source validation.
- A stopped restore reports partial states and can itself be rolled back from its new bundle.

## Open questions

User policy is settled. Recovery schema, command spelling and coordination
are draft engineering choices. The lock validation above and raw-export
format integration remain specification acceptance work, not implementation
authorization. [Bundle cleanup](recovery-cleanup.md) and
[base cleanup](base-cleanup.md) depend on these reference formats, not on
delivery of the restore command.
