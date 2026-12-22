# Asset update

**Date**: 2026-12-12

**Status**: accepted

## Synopsis

`lds asset update` updates recorded raw templates and guides from shipped
defaults. It bypasses project and user overrides and keeps recovery beside
the owning manifest and bases. These are the [accepted rules](../specs/asset-update.md#accepted-policy).
The arguments, options and results below follow the accepted specification.

```sh
lds asset update <asset>... [--scope project|user] [--project-root <root>] [--dry-run] [--force] [--json]
```

## Commands

### `asset update`

Give one or more shipped template or guide names as for [export](asset-export.md).
Do not supply filesystem paths, rendered pages or patterns. Each distinct
name runs once, in argument order. The entire batch uses one scope.

| Option | Effect |
| --- | --- |
| `--scope project` | Default. Update `.lds/assets/<asset>` and save recovery in `.lds/updates/<id>/` |
| `--scope user` | Update `<user-root>/<asset>` and save recovery in `<user-root>/updates/<id>/` even outside projects |
| `--project-root <root>` | Select the project instead of walking up to the nearest `.lds/`. Reject with user scope |
| `--dry-run` | Check every target and show changes without writes |
| `--force` | Allow edited exports after saving recovery. Never create missing targets or bypass base checks |
| `--json` | Use JSON for results and errors |

The user root is `$XDG_CONFIG_HOME/lds` or `~/.config/lds` by default.

```sh
lds asset update templates/user-guide.md guide/create.md --scope project --dry-run
lds asset update templates/user-guide.md guide/create.md --project-root ./project
lds asset update guide/create.md --scope user --dry-run --force --json
lds asset update guide/create.md --scope user --force
```

Review the diff before using force. It discards local edits from the live
file. The bundle keeps them in `ours.md`. An edited export refuses even
in preview unless you specify force. No existing page changes.

## Output

Text reports each asset, destination, status, source and hash changes,
diff and any recovery directory. Success JSON has `schemaVersion: 1`,
`scope`, `root` (absolute project or user root), `dryRun` and `targets`.
Each target gives `asset`, root-relative `path`, `status`, `modified`,
`before` and `after` (each with `source` and `template`), and `diff`.
`modified` compares the live bytes with the recorded base. Applied changes
also give `recovery`, the absolute target bundle directory. A refused
target gives `reason`. After an incomplete application, a target gives
`fileState` and `entryState`.

Before a project-scope run saves its first recovery bundle, it adds the
line `updates/` to `.lds/.gitignore`. JSON then gives `ignore` with the
value `created` or `updated`. Text gives a line such as
`created .lds/.gitignore`.

Statuses are `current`, `would-update` and `updated`. A source change can
give `updated` with an empty diff. Errors leave stdout empty. The standard
error on stderr includes available findings, diffs and recovery locations.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success, including preview and current targets |
| 1 | Project not found or shipped asset unavailable (`not-found.asset` for an asset) |
| 2 | Missing arguments, invalid scope or incompatible flags |
| 3 | `refusal.asset-update` for ineligible targets or invalid manifest, or `refusal.update-conflict` for changes before retention |
| 4 | Internal error, including `internal.update-recovery` during retention or `internal.update-incomplete` during application |

After an incomplete update, inspect the reported file and entry states
separately. Check the [saved snapshots](../specs/asset-update.md#raw-export-bundles)
before taking further action. Never replace a whole manifest with a
single-entry snapshot. The [rendered-page command](template-update.md)
does not repair raw exports.
