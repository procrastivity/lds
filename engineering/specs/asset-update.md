# Asset update

**Date**: 2026-12-12

**Status**: accepted

## Overview

This specification defines [BDS-330](https://linear.app/beausimensen/issue/BDS-330).
The user accepted the reviewed draft and authorized implementation.
`lds asset update` applies shipped defaults to recorded raw exports.

## Accepted policy

Beau selected four rules:

- Use `lds asset update` for raw exported templates and guides.
- Take replacement bytes from shipped defaults. Bypass both override levels.
- Update only exports that the owning manifest records in the first version.
- Keep recovery beside that manifest and its bases. Use `.lds/updates/<id>/`
  for project exports and `<user-root>/updates/<id>/` for user exports.

User scope works outside a project. The user root is `$XDG_CONFIG_HOME/lds`
or `~/.config/lds`. [Export](asset-export.md) still refuses every existing
destination. Normal lookup still accepts unrecorded overrides. Update never
enrolls them or applies an override to existing pages. Only an explicit
[template update](template-update.md) applies changed templates to named pages.

[ADR-0002](../decisions/0002-embedded-templates-and-manifest.md) requires
raw bytes, a diff and force for edits, and all three update inputs.
[ADR-0006](../decisions/0006-retain-override-bases.md) governs base retention.
The remaining sections and the [command reference](../reference/asset-update.md)
define the accepted mechanics.

## Behavior

### Check every target before writing

Select one scope and process explicit asset names in first occurrence order.
Require safe export names under `templates/` or `guide/`. Accept installed
templates and guides even when the binary has no embedded copy.
Use the [export paths](../reference/asset-export.md#asset-export) for that
scope. Validate the entire schema-1 manifest. Require one entry at the
derived path with the requested `asset` and `source` of `default` or
`embedded`. Require empty `vars` and equal `template` and `rendered` hashes.
A matching asset name on a page does not qualify.
Require regular files and safe directories. Reject traversal and symlinks
below the owning root, including on manifest, base and recovery paths.

Collect three byte sequences without rendering or normalizing line endings:

- `base`: verify the recorded SHA-256 against embedded history, then the
  scope's retained store if needed. For legacy entries without a stored
  copy, accept a live asset only if its hash matches. Never replace a
  corrupt object or guess a missing base from a newer override.
- `ours`: read the selected export and record its permission bits.
- `theirs`: use export's shipped lookup for the same name. Read the
  installed share copy (`default`) with embedded fallback (`embedded`).

Keep `path` and `asset`. Set `source` to the shipped source, leave `vars`
empty and set both hashes to the SHA-256 of `theirs`. Compare the full
proposed entry with the original. Show a unified diff from `ours` to
`theirs` and report source and hash changes even for an empty diff.

### Outcomes for both templates and guides

Apply the first matching row. Force skips only the edited-file refusal.

| Condition | Result |
| --- | --- |
| Missing or invalid record, rendered page or wrong scope | Refuse without enrollment |
| Missing or unsafe file, unavailable default or unverifiable base | Refuse even with force |
| `ours` differs from `base` without force | Report the edit and diff, then refuse even if `ours` equals `theirs` |
| `ours` equals `theirs` and the entry matches | `current`, no writes or bundle |
| `ours` equals `theirs` but the entry differs | Save recovery and change only the entry |
| `ours` differs from `theirs` | Save recovery, replace the file and update the entry if needed |

Collect all available findings. One refusal stops the whole batch before
any write. Preview runs the same checks, including force checks. It reports
`would-update` for changes and creates no files, bases or directories.

## Data schema

### Raw export bundles

Use the [operation index and completion protocol](recovery-restore.md#new-operations-identify-all-targets-before-replacement)
for raw updates. Restore support remains separate draft work.
Create one random 128-bit lowercase hexadecimal batch ID for all changes.
Set `version: 1`, `operation: asset-update` and the selected `scope` in
`operation.yaml`. List only changed targets, including entry-only changes.
Give each a distinct numbered directory, `kind: export` and its manifest
`path`. Require `.lds/assets/<asset>` relative to the project root or
`<asset>` relative to the user root. Check both snapshots against the raw
entry rules and the same safe template or guide name. Recovery does not
require that name to remain in today's shipped catalog.

In project scope, bundles are local to the clone. Before the first
bundle, the command adds the line `updates/` to `.lds/.gitignore`, or
creates that file, and keeps the other lines. The user root is not in a
project, so user scope writes no ignore file.

| Payload in each directory | Contents and references |
| --- | --- |
| `base.md` | Exact raw bytes matching the original entry's `template` |
| `ours.md` | Before file, including any edits |
| `theirs.md` | After file, matching the proposed entry's `template` |
| `before.yaml` | Schema-1 manifest with only the original entry |
| `after.yaml` | Schema-1 manifest with only the proposed entry |

Mark both file and entry present on each side. Reference each snapshot by
batch-relative name and SHA-256. Record the same permission bits for both
files. Include all five paths and hashes in `files`, even for identical
bytes. Verify `ours.md` against its own snapshot hash, not the baseline.

The index's `files` field maps batch-relative names to lowercase SHA-256
values without a prefix. Each target uses `directory` for its numbered
directory. Each present component has `present: true`, `snapshot` and
`sha256`. File components also have `permissions`, an integer with the
permission bits. The `complete` file contains the index's lowercase SHA-256
without a prefix or final newline.

## Error handling

1. Recheck the manifest and all selected files against preflight before
   writing. Stop without writes on an observed change.
2. Retain both raw bases for every change. Use embedded history when
   available, otherwise verify or exclusively create `bases/<sha256>` in
   the owning store. Use lowercase hex without the prefix. Never rely on
   a live fallback after replacement.
3. Exclusively write and sync the index before any payload. Create and
   sync all payloads and their directories. Publish `complete` with the
   index SHA-256 and sync it and the directory chain before application.
   Failure in steps 2 or 3 can leave bases or partial recovery data.
   It leaves all exports and manifest entries untouched.
4. Before each change, recheck path safety, file bytes, permissions and
   expected manifest bytes, including earlier successful changes. Replace
   changed bytes atomically with the same permission bits. Recheck the
   manifest before atomically saving only the matching entry change.
   Preserve schema 1 and unrelated entries. Sync writes before continuing.

Stop on the first application error or observed change. Keep earlier
successes. Read back each planned file and entry independently. Report
`original`, `proposed`, `both` for identical matching states, or `unknown`
for missing, unreadable or unexpected state. Include recovery paths and
identify unattempted targets. A failed sync can follow a successful rename.
Never replay blindly. The batch is not a transaction and a writer can
still race a final check.

## Integration points

[ADR-0008](../decisions/0008-restore-saved-recovery-states.md) accepts
explicit saved-state restore. It does not accept this format or supply
raw restore support. A future reader must validate the export rules above.
Rollback pairs `ours.md` with `before.yaml`. Completion pairs `theirs.md`
with `after.yaml`. Neither resolves a new default or uses the rendered
[merge](template-merge.md) result.

[Bundle cleanup](recovery-cleanup.md) must identify exports from validated
metadata. A complete bundle describes intent, not application success.
[Base cleanup](base-cleanup.md) must protect both saved `template` hashes
and all live references in scope. An edited `ours.md` hash alone adds no
base reference. Uncertain references block collection. Writers must join
the proposed [scope coordination](recovery-restore.md#scope-coordination-protects-references)
before destructive cleanup can overlap them. None of these commands is a
prerequisite for asset update. Update never merges, restores or deletes recovery data.

## Acceptance cases

Run these cases against the implementation with distinct recorded,
edited and shipped bytes. Check both text and JSON results.

| Setup or fault | Expected result |
| --- | --- |
| Project template with literal `{{title}}`, CRLF and both overrides | Share bytes survive exactly. Without share, use embedded bytes |
| User guide outside any project, with custom and default user roots | Only the selected user root holds the changed export, entry, bases and recovery |
| Non-embedded old and new bytes in each scope | Recover both by hash after the live assets change again |
| Duplicate name, another export and a page made from that override | Process once. Keep the other export, page, index, entries and page base unchanged |
| One valid target beside an unrecorded, missing or unsafe target | No writes even with force. Normal lookup still accepts an unrecorded override |
| Corrupt base or missing base without a verified fallback | Refuse the batch even with force |
| Edited guide already equal to the new default | Refuse without force. Forced preview writes nothing. Forced apply saves both entries without rewriting the file |
| Edited template, different default, mode `0640` | Show diff. Forced update keeps mode and exact edits in `ours.md`. Repeat is current |
| Only shipped source changes | Retain a complete bundle and update provenance despite an empty diff |
| Two changes and one current file | Verify both sets of five payload hashes and the completion marker before the first change. Omit the current file |
| Manifest changes before retention, or last bundle fails to sync | First case writes nothing. Neither case changes any target or entry |
| Second file changes after retention | Stop before replacing it. Keep the first success and report the unexpected bytes as unknown |
| Manifest rename fails before or after taking effect | Report proposed file with original or proposed entry respectively. Failed read-back reports unknown |
