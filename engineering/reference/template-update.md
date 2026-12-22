# Template update

**Date**: 2026-12-11

## Synopsis

```sh
lds template update <page>... [--template <asset>] [--migration <file>] [--dry-run] [--force] [--project-root <root>] [--json]
```

Apply the current version of each page's recorded template. Use this
command only when replacing a rendered page with a new rendering is
the intended change. It does not merge edits into the new rendering.

## Arguments and options

| Argument or option | Meaning |
| --- | --- |
| `<page>...` | One or more existing, manifest-recorded rendered pages. Paths are relative to the current directory, or absolute within the selected project. Duplicate paths run once. |
| `--template <asset>` | Switch all named pages to one explicit identity, such as `templates/spec-rfc.md`. Different destinations need separate invocations. |
| `--migration <file>` | Read version-1 YAML with per-page `rename`, `remove` and `set` variable operations. The filename is relative to the current directory. |
| `--dry-run` | Show proposed diffs and outcomes without writing pages, manifests, bases or recovery files. |
| `--force` | Permit replacement of edited pages after saving recovery data. Missing or corrupt bases still refuse. |
| `--project-root <root>` | Select the project instead of walking up to the nearest `.lds/`. Relative page paths still start at the current directory. |
| `--json` | Emit one success value on stdout, or the standard error envelope on stderr. |

The command resolves the selected asset through project, user, share,
then embedded sources. Without the new options, it keeps the recorded
identity and variables, including title and date. A later config change
does not switch a page's template type. The strict renderer still refuses
missing and unused variables after any explicit migration.

The destination must name an asset below `templates/` that lds ships.
Installed-share additions also qualify. Project and user overrides can
replace shipped names, but cannot introduce names. Cross-kind templates
and different template extensions are allowed. Page paths and extensions
stay unchanged. Switching does not reclassify a page's location, and
`lds check` can report the resulting structural mismatch.

A README index variable is the exception for plain updates. The command
computes it again from the folders. It also fills one that the entry lacks, such as
`{{other}}` in a user README from an older template. So an update also
refreshes a stale index, even when the template has not changed. The page
then shows `would-update`, not `current`.
With `--template` or `--migration`, recorded values and explicit operations
determine the variables. These options do not recompute README indexes or
fill missing values from the folders.

Named scaffold READMEs and appendices are eligible. Raw exported assets,
guides, unmanaged files and paths outside the project are not eligible.
The command does not update unnamed pages, indexes or appendix parents.

## Examples

Preview two pages before applying their update:

```sh
lds template update engineering/specs/login.md docs/guides/login.md --dry-run
lds template update engineering/specs/login.md docs/guides/login.md
```

Preview replacement of an edited page, then apply it:

```sh
lds template update engineering/specs/login.md --dry-run --force
lds template update engineering/specs/login.md --force
```

An edited target without force refuses the whole batch. Preview uses
the same eligibility checks and returns the same refusal. No command
requires a clean Git worktree or an interactive confirmation.

## Switch templates and migrate variables

Preview a switch using each page's recorded variables:

```sh
lds template update engineering/specs/login.md --template templates/spec-rfc.md --dry-run
```

For different variable names or values, create a migration file. Each
key below `pages` is a clean project-root-relative path, independent of
the invocation directory. Name every target on the command line too.
Entries for unnamed targets refuse the whole batch.

```yaml
version: 1
pages:
  engineering/specs/login.md:
    rename: {title: heading}
    remove: [date]
    set: {owner: Platform}
  engineering/specs/logout.md:
    rename: {title: heading}
    remove: [date]
    set: {owner: Identity}
```

This example needs a destination override whose placeholders are exactly
`heading` and `owner`. It preserves each page's distinct title under
`heading`, explicitly removes `date`, and supplies different owner values.

```sh
lds template update engineering/specs/login.md engineering/specs/logout.md --template templates/spec-rfc.md --migration migration.yaml --dry-run
```

Remove `--dry-run` to apply the rendering. Add `--force` only when you
intend to replace local edits. Omit `--template` to migrate variables
while updating each page's recorded identity.

The operations have these rules:

- `rename` reads original values and consumes source names. Swaps work.
- `remove` requires an existing name. Unused names never disappear implicitly.
- `set` supplies new values or replaces existing values. Use YAML strings.
- Unmentioned names keep their values. Pages without operations keep all values.

Empty and multiline values are allowed. Quote numeric-looking strings.
Values containing `{{name}}` are inserted literally, without another pass.
No operation reads the clock or environment. Changing title, date, ADR
number or parent variables does not rename files or edit neighboring pages.

Missing sources, duplicate removals and rename collisions refuse. A name
cannot be removed and renamed, removed and set, or renamed into and set.
Malformed documents, duplicate keys and unknown fields are input errors.
Do not replay a migration blindly after partial application. A rename or
removal can refuse once its original source no longer exists.

## Adopt the ADR amendment rules

A project that lds made before the amendment rules can adopt them. The
rules are in the decisions README, and the authority order in the
engineering README points to them.

First update the decisions README:

```sh
lds template update engineering/decisions/README.md
```

A plain update of the engineering README keeps the old first item,
because `authority_order` is a recorded variable. Set it with a migration
file. The value is the whole list. This file is for a project that skips
behaviors:

```yaml
version: 1
pages:
  engineering/README.md:
    set:
      authority_order: |-
        1. Decisions: the accepted ADRs and their amendments. To change one,
           follow [Change an accepted ADR](decisions/README.md#change-an-accepted-adr).
        2. Product
        3. Architecture
        4. Specs
        5. Reference
        6. Implementation
        7. The user track, below all of engineering. It is a view of these
           documents, so in a conflict the user page is wrong.
```

When the project uses behaviors, the list has one more item:

```yaml
version: 1
pages:
  engineering/README.md:
    set:
      authority_order: |-
        1. Decisions: the accepted ADRs and their amendments. To change one,
           follow [Change an accepted ADR](decisions/README.md#change-an-accepted-adr).
        2. Behaviors, but only when they run in CI and pass. When they do not
           run, they rank with Specs.
        3. Product
        4. Architecture
        5. Specs
        6. Reference
        7. Implementation
        8. The user track, below all of engineering. It is a view of these
           documents, so in a conflict the user page is wrong.
```

Then apply the file:

```sh
lds template update engineering/README.md --migration migration.yaml
lds check
```

The link is relative to the engineering README. When the config moves a
track or the decisions folder, change the page paths and the link. When
the project skips decisions, keep the list that it has.

Both updates refuse a page that has local edits.

Do not run `template update` on an ADR that has content, because the
command replaces the page. The new ADR templates apply to new pages. The
rules take the approver from the Decision-Makers line of the ADR, so add
that line to an accepted ADR that has none.

## Output and exit codes

Text output gives the manifest state, each page's outcome and its diff.
Applied pages also name their recovery directory. A diff compares the
current page with the proposed rendering in one unified hunk.

JSON success has `schemaVersion: 1`, `root`, `dryRun`, `manifest` and
`pages`. Each page has `path` and `status`. It can also have `diff` and
`recovery`. A refused page has `reason`. Normal statuses are `current`,
`would-update` and `updated`. The manifest state is `unchanged` or
`updated`.

Before a run saves its first recovery bundle, it adds the line
`updates/` to `.lds/.gitignore`. JSON then has `ignore` with the value
`created` or `updated`. Text output gives a line such as
`created .lds/.gitignore`.

Switching or migration adds optional `before` and `after` page entries
to JSON output and prints them as JSON lines in text output. Each entry
has `path`, `asset`, `source`, `template`, `vars` and `rendered` fields.
Migration also reports the requested `migration` operations for that page.
Refusals include available original and proposed data. A proposed entry
can have no rendered hash when variable validation fails. No page diff
is reported until rendering succeeds.

Identity or variable changes still retain recovery and update provenance
when rendered bytes match. Equal provenance and bytes remain a no-op.

Failures keep stdout empty. The error envelope remains
`{"error":{"code":"...","message":"..."}}`. Its message contains
per-page findings and any available diffs or recovery locations.

| Exit | Meaning |
| --- | --- |
| 0 | The update or preview succeeded. Already-current pages are also success. |
| 1 | Project discovery, manifest validation or migration input failed. |
| 2 | Arguments or flags are invalid. |
| 3 | A target refused, or a change was detected before recovery writes. |
| 4 | Recovery retention or application failed. Inspect the reported state. |

`refusal.template-update` reports target failures before writes.
`validation.template-migration` reports unreadable or invalid migration input.
`refusal.update-conflict` reports an observed change before recovery
writes. `internal.update-recovery` means retention failed before page
replacement. It can leave partial recovery files or retained bases.
`internal.update-incomplete` means application stopped and may be partial.

## Recover a page without losing neighboring entries

Each replacement saves five files under `.lds/updates/<id>/<number>/`.
The reported number identifies a target in that batch.

| File | Contents |
| --- | --- |
| `base.md` | Original template rendered with the recorded variables. |
| `ours.md` | Exact page bytes read before replacement, including local edits. |
| `theirs.md` | Proposed replacement bytes. |
| `before.yaml` | Version 1 manifest with only this page's original entry. |
| `after.yaml` | Version 1 manifest with only this page's proposed entry. |

Raw non-embedded templates stay in `.lds/bases/`. Keep these bases with
the recovery bundle. LDS never removes recovery bundles automatically.
The Markdown file names describe their roles, even for a `.feature` page.

Recovery bundles are local, and git does not take them in. Before the
command saves a bundle, it adds the line `updates/` to `.lds/.gitignore`,
or it creates that file. It keeps the other lines in the file. Commit
`.lds/.gitignore` and `.lds/bases/`. After you commit the update, git
history holds the page before and after the update. On a new clone, no
bundle exists, so use git to recover a page there.

`lds check` gives the
advisory `state.updates-not-ignored` when no ignore rule covers
`.lds/updates/`. It gives `state.updates-tracked` when git tracks files
in that folder. To untrack them, run `git rm -r --cached .lds/updates`
and commit.

After an application failure, stop before retrying. The error reads back
page bytes and manifest entries. It labels each as `matches-original`,
`matches-proposed`, or unknown. Compare disk contents with the bundle
before choosing which state to keep. The batch is not a transaction.

To restore the previous state, copy `ours.md` to the path recorded in
`before.yaml`. Replace only that path's entry in `.lds/manifest.yaml`
with its entry from `before.yaml`. Keep every other manifest entry.
The restored page can remain modified relative to its original base.
Do not change the old rendered hash to mark those edits as generated.

To keep the proposed state after a partial failure, first confirm that
the page matches `theirs.md`. Then replace only its manifest entry with
the entry from `after.yaml`. Inspect unexpected content before changing
it. Never replace the whole project manifest with a one-page snapshot.

Review the resulting Git diff and run `lds check`. This release has no
restore command or automatic three-way merge. After a switch or migration,
the saved before/after entries preserve their respective identities and
variables. Do not use the proposed variables to reconstruct the old base.

## Related documents

- [Template update specification](../specs/template-update.md)
- [Asset export](asset-export.md)
- [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)
- [ADR-0006](../decisions/0006-retain-override-bases.md)
