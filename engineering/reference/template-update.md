# Template update

**Date**: 2026-12-11

## Synopsis

```sh
lds template update <page>... [--dry-run] [--force] [--project-root <root>] [--json]
```

Apply the current version of each page's recorded template. Use this
command only when replacing a rendered page with a new rendering is
the intended change. It does not merge edits into the new rendering.

## Arguments and options

| Argument or option | Meaning |
| --- | --- |
| `<page>...` | One or more existing, manifest-recorded rendered pages. Paths are relative to the current directory, or absolute within the selected project. Duplicate paths run once. |
| `--dry-run` | Show proposed diffs and outcomes without writing pages, manifests, bases or recovery files. |
| `--force` | Permit replacement of edited pages after saving recovery data. Missing or corrupt bases still refuse. |
| `--project-root <root>` | Select the project instead of walking up to the nearest `.lds/`. Relative page paths still start at the current directory. |
| `--json` | Emit one success value on stdout, or the standard error envelope on stderr. |

The command resolves the recorded asset through project, user, share,
then embedded sources. It keeps the recorded variables, including title
and date. A later config change does not switch a page's template type.
Different placeholder names refuse, including unused recorded variables.

A README index variable is the exception. The command computes it again
from the folders. It also fills one that the entry lacks, such as
`{{other}}` in a user README from an older template. So an update also
refreshes a stale index, even when the template has not changed. The page
then shows `would-update`, not `current`.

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

## Output and exit codes

Text output gives the manifest state, each page's outcome and its diff.
Applied pages also name their recovery directory. A diff compares the
current page with the proposed rendering in one unified hunk.

JSON success has `schemaVersion: 1`, `root`, `dryRun`, `manifest` and
`pages`. Each page has `path` and `status`. It can also have `diff` and
`recovery`. Normal statuses are `current`, `would-update` and `updated`.
The manifest state is `unchanged` or `updated`.

Failures keep stdout empty. The error envelope remains
`{"error":{"code":"...","message":"..."}}`. Its message contains
per-page findings and any available diffs or recovery locations.

| Exit | Meaning |
| --- | --- |
| 0 | The update or preview succeeded. Already-current pages are also success. |
| 1 | Project discovery or manifest validation failed. |
| 2 | Arguments or flags are invalid. |
| 3 | A target refused, or a change was detected before recovery writes. |
| 4 | Recovery retention or application failed. Inspect the reported state. |

`refusal.template-update` reports target failures before writes.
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
restore command, template-switching option or automatic three-way merge.

## Related documents

- [Template update specification](../specs/template-update.md)
- [Asset export](asset-export.md)
- [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)
- [ADR-0006](../decisions/0006-retain-override-bases.md)
