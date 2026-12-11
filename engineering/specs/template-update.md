# Template update

**Date**: 2026-12-11

**Status**: accepted

## Overview

`lds template update` applies changed templates to named rendered pages.
It follows [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)
and [ADR-0006](../decisions/0006-retain-override-bases.md). The
[command reference](../reference/template-update.md) gives usage and
manual recovery instructions.

The first version updates recorded template identities only. It does
not switch templates, update raw exported assets or guides, merge edits,
restore bundles automatically, or collect retained data.

The draft follow-ups specify [opt-in merging](template-merge.md),
[saved-state restore](recovery-restore.md),
[bundle cleanup](recovery-cleanup.md) and [base cleanup](base-cleanup.md).
They describe future work, not commands available in this version.

## Behavior

### Preflight reads every target before writes

1. Find the project and load its manifest. Normalize explicit paths
   relative to the current directory. Process each unique path once.
2. Require regular files within the project, without following symlinks.
   Each target must have a rendered-template entry in the manifest.
3. Recover the recorded raw template by hash. Try embedded history,
   then retained bases, then a matching live template for legacy entries.
   A corrupt retained base never falls through to another source.
4. Render the base with recorded variables. Its hash must equal the
   entry's rendered hash. Resolve the recorded asset's current version
   through the normal asset chain and render it with the same variables.
5. Compare the current page with its recorded rendered hash. Refuse an
   edited page without force, and show its current-to-proposed diff.
6. Report all targets. If any refuses, write nothing. A successful
   dry run also writes nothing, including no new recovery directories.

A README index variable is a value that lds computes from the folders.
When the update names a README, it computes each index variable of the new
template again, instead of using the recorded value: `{{index}}`, the
`{{getting_started}}` to `{{explanation}}` lists, `{{layers}}` and
`{{other}}`. It fills a variable that the recorded entry lacks, such as
`{{other}}` in a user README from an older template. The base render still
uses the recorded variables, so the recorded hash check stays exact. The
other recorded variables stay, such as `{{engineering}}`, title and date.

This recompute also refreshes a stale index when the template has not
changed. The base render has the recorded text, and the proposed render has
the current index, so the page shows `would-update`, not `current`.

Template selection does not consult the layer's current config choice.
The existing strict renderer refuses both missing and unused variables.
It does not take new values from the clock or environment.

An entry with the same template, source, variables and rendered bytes
is current. Current pages create no bundles or manifest writes. A source
or template change can update provenance even when output bytes match.

### Recovery completes before the first replacement

After preflight, check that the manifest and all target pages still match
the bytes that preflight read. Retain old and new raw templates when
embedded history does not hold them. Save every required recovery bundle
before replacing the first page.

Each bundle holds base, ours, theirs and the old and proposed entries.
Exclusive file creation prevents overwriting saved data. Sync each file
and its directory entries before relying on the bundle. A retention
failure leaves pages and manifest entries untouched, but can leave
retained bases and incomplete bundles.

### Application keeps successful page entries

Before each replacement, recheck the page and manifest. Replace the page
atomically and keep its permission bits. Write its new manifest entry
before proceeding to the next page. Keep unrelated entries and schema 1.
No other page, README or appendix parent changes implicitly.

A concurrent writer can still race the final check and rename. These
checks detect observed changes. They are not cross-process serialization.
Git remains the review boundary and no clean worktree is required.

## Data Schema

The project manifest retains its existing fields: `path`, `asset`,
`source`, `template`, `vars` and `rendered`. An updated entry keeps its
path, asset and variables. It records the newly resolved source, raw
template hash and rendered hash.

A batch uses a random 128-bit directory identifier. Each changed target
gets a numbered directory under `.lds/updates/<id>/`. Its five files are
`base.md`, `ours.md`, `theirs.md`, `before.yaml` and `after.yaml`.
The YAML files are schema-1 manifests with exactly one page entry.
They are not whole-project manifest backups.

The raw templates referenced by both entries remain recoverable through
embedded history or `.lds/bases/`. Recovery bundles are immutable to the
command and have no automatic cleanup policy.

## Error Handling

Preflight returns `refusal.template-update` if any page is ineligible.
This includes modified files without force, missing or corrupt bases,
incompatible variables, unmanaged files, raw exports and unsafe paths.
Force does not bypass these checks except the modified-file refusal.

An observed change before retention returns `refusal.update-conflict`.
A retention failure returns `internal.update-recovery`. Once application
starts, failures return `internal.update-incomplete` and stop further
replacements. Do not replay a failed operation blindly.

An application error reads back current pages and manifest entries.
It reports matches to original or proposed state, or reports unknown
state when neither matches or reading fails. It names recovery locations.
Even a rename error can follow a completed replacement if directory sync
fails, so the error does not assume that the page stayed unchanged.

The command does not promise a batch-wide filesystem transaction.
A page replacement can succeed before its manifest update fails.
The saved entries support manual reconciliation without replacing
unrelated manifest entries.

## Integration Points

The CLI registers `template` as a command family with an annotated update
leaf. The command uses the existing project root, asset resolver,
deterministic renderer, base store and safe filesystem APIs.
The output follows the existing JSON success and error conventions.

Export stays create-only. `init` and `new` keep their existing page
protections. README index maintenance keeps using its recorded template
until an explicit update names that README.

## Verification

Public-command tests check preview and refusal without writes, recorded
template selection, both override scopes, exact recovery bytes and force.
They also check mixed batches, invalid bases and targets, variable
incompatibility, current-page no-ops and page permission preservation.
Filesystem permission fixtures exercise recovery, page and manifest write
failures, including a successful first page followed by a failed second.

## Open Questions

None for this first version. Template switching, automatic three-way
merging and automatic recovery or cleanup remain separate work.
