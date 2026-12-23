# Template update

**Date**: 2026-12-11

**Status**: accepted

## Overview

`lds template update` applies changed templates to named rendered pages.
It follows [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)
and [ADR-0006](../decisions/0006-retain-override-bases.md). The
[command reference](../reference/template-update.md) gives usage and
manual recovery instructions.

Updates use recorded template identities and variables by default.
Explicit options can switch template identities and migrate variables.
The command does not update raw exported assets or guides, merge edits,
restore bundles automatically, or collect retained data.

[`lds asset update`](asset-update.md) updates raw exported assets and
guides.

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
   entry's rendered hash. Resolve the selected asset through the normal
   asset chain. Render it with the proposed variables.
5. Compare the current page with its recorded rendered hash. Refuse an
   edited page without force, and show its current-to-proposed diff.
6. Report all targets. If any refuses, write nothing. A successful
   dry run also writes nothing, including no new recovery directories.

A README index variable is a value that lds computes from the folders.
When a plain update names a README, it computes each index variable of the
new template again, instead of using the recorded value: `{{index}}`, the
`{{getting_started}}` to `{{explanation}}` lists, `{{layers}}` and
`{{other}}`. It fills a variable that the recorded entry lacks, such as
`{{other}}` in a user README from an older template. The base render still
uses the recorded variables, so the recorded hash check stays exact. The
other recorded variables stay, such as `{{engineering}}`, title and date.

This recompute also refreshes a stale index when the template has not
changed. The base render has the recorded text, and the proposed render has
the current index, so the page shows `would-update`, not `current`.
Explicit `--template` or `--migration` disables this recompute. Those
invocations use recorded values plus explicit variable operations, including
for README indexes. They do not infer missing values from the folders.

Template selection does not consult the layer's current config choice.
Without `--template`, each page uses its recorded asset identity.
`--template <asset>` selects one explicit destination for every target.
The value is a canonical asset identity such as `templates/spec-rfc.md`.
Only shipped names resolve, including installed-share additions. Project
and user overrides can replace those names, but cannot introduce names.
The resolver uses project, user, share, then embedded copies.

Cross-kind destinations are allowed, including a different template file
extension. Switching does not rename or move a page, change its extension,
or update configuration. A structural mismatch can produce check findings.
Different destinations require separate invocations and preflight batches.

The existing strict renderer refuses both missing and unused variables.
It does not take new values from the clock or environment.

An entry with the same asset, template, source, variables and rendered bytes
is current. Current pages create no bundles or manifest writes. A source
or provenance change can require recovery even when output bytes match.

### Migration changes variables explicitly per page

`--migration <file>` reads one version-1 YAML document. Its `pages` mapping
uses clean project-root-relative paths. The filename follows the current
directory. Page arguments still select the targets. A migration entry
outside that target set refuses the batch. Duplicate keys and unknown
fields are invalid input. Pages without operations keep recorded values.

Each page can have `rename`, `remove` and `set` operations:

- `rename` maps original names to new names and preserves their values.
- `remove` lists recorded names to remove explicitly.
- `set` maps names to literal string values, for additions or replacements.
- Unmentioned names retain their recorded values.

Read all rename values from the original map. Remove all rename sources
and explicit removals, then insert rename destinations and supplied values.
This makes swaps independent of operation order. A rename consumes its
source and needs no separate removal. Removed values stay in recovery.

Missing sources, duplicate removals, duplicate rename destinations and
destinations that collide with unconsumed names refuse. A name cannot be
removed and renamed as a source, removed and set, or renamed into and set.
All final variable names must match the destination template exactly.
Unused variables require explicit removal. Force does not waive this rule.

Values and operation names must be YAML strings. Empty and multiline
values are supported. Quote numeric-looking values. No substitutions occur
inside supplied values. Explicit changes to title, date, ADR number and
parent values do not change paths, indexes, parents or neighboring pages.

Migration works with or without switching. One switching destination still
applies to every page, while each page has its own variable operations.
Migration files are inputs, not resumable operation journals. A repeated
rename or removal can refuse after its source has been consumed.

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
path. It records the selected asset, source, raw template hash, proposed
variables and rendered hash. Original entries in recovery retain their
original identities and variables.

A batch uses a random 128-bit directory identifier. Each changed target
gets a numbered directory under `.lds/updates/<id>/`. Its five files are
`base.md`, `ours.md`, `theirs.md`, `before.yaml` and `after.yaml`.
The YAML files are schema-1 manifests with exactly one page entry.
They are not whole-project manifest backups.

The raw templates referenced by both entries remain recoverable through
embedded history or `.lds/bases/`. Recovery bundles are immutable to the
command and have no automatic cleanup policy.

Bundles are local to the clone. Preflight plans `.lds/.gitignore` when
the batch saves a bundle. Before the first bundle, the command adds the
line `updates/` to the file, or creates it, and keeps the other lines.
A symlink at that path refuses with `refusal.unsafe-path`. A dry run
and a batch of current pages write no ignore file. The result reports
`ignore: created` or `ignore: updated` when the command wrote the file.

## Error Handling

Unreadable or malformed migration input returns `validation.template-migration`
with exit 1. Invalid flags, including different destination selectors in
one invocation, remain usage errors with exit 2.

Preflight returns `refusal.template-update` if any page is ineligible.
This includes modified files without force, missing or corrupt bases,
incompatible variables, conflicting operations, unnamed migration targets,
unmanaged files, raw exports and unsafe paths.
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
Switching tests cover all resolver scopes and equal-byte identity changes.
Migration tests cover distinct per-page operations, swaps, literal values,
exact old/new recovery and input or operation refusal without writes.

## Open Questions

None for switching and variable migration. Automatic three-way merging
and automatic recovery or cleanup remain separate work.
