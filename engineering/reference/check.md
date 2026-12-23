# Check

**Date**: 2026-12-22

---

## Synopsis

`lds check` checks the documents of a project against
[`.lds/config.yaml`](config.md). It writes nothing without `--fix`.

```sh
lds check [--fix] [--project-root <root>] [--json] [-v]
```

---

## Options

| Option | Short | Description | Default |
| --- | --- | --- | --- |
| `--fix` | - | Remove empty user type folders and stale README entries, then check again. See [What `--fix` changes](#what---fix-changes) | off |
| `--project-root <root>` | - | Name the project root | The nearest folder, from the current folder upward, that holds `.lds/` |
| `--json` | - | Print the report as one JSON value | off |
| `--verbose` | `-v` | Write the project root and each skipped item to stderr | off |
| `--help` | `-h` | Show help | - |

---

## What check reads

- The root `README.md`.
- Each `.md` file below the track roots, and below a layer folder that
  `layers.<layer>.path` moves.
- Each `.feature` file directly in the behaviors folder. It gets the index
  rule and the marker rules only.

Check does not follow symlinks. It skips a page that is larger than 1 MiB
or is not UTF-8.

---

## Output

Each finding is one line on stdout. The lines are in order of path, line
and code. A finding about a whole file or folder has no line number.

```text
<path>:<line>: <severity>: <code>: <message>
```

The severity is `error` or `advisory`. An error finding makes the run
exit 1. An advisory finding never fails the run.

---

## Finding codes

### Links

These findings are errors. In a page below an `other/` folder they are
advisory, but not in the `README.md` of that folder.

| Code | Cause |
| --- | --- |
| `link.broken` | The target of the link does not exist |
| `link.anchor-missing` | The target page does not have the anchor |
| `link.undefined-reference` | A reference link has no definition |

### Layout

| Code | Severity | Cause |
| --- | --- | --- |
| `layout.unknown-folder` | error | A folder with files in the engineering root is not a layer folder, or a page is directly in that root |
| `layout.skipped-layer` | advisory | A folder exists for a layer that the config sets to `skip` |
| `layout.user-unsorted` | advisory | The user track root holds Markdown outside its type folders and `other/` |
| `layout.empty-type` | advisory | A user type folder holds its README and nothing else |
| `maintenance.copy` | error | The `maintenance/` folder in the engineering root holds an old `audit.md`, `refine.md`, `sync.md` or `update.md` |

### Decisions and appendices

| Code | Severity | Cause |
| --- | --- | --- |
| `adr.bad-name` | error | The file name of an ADR does not have the form `NNNN-<slug>.md` |
| `adr.duplicate-number` | error | Two ADRs have the same number |
| `adr.number-gap` | advisory | The ADR numbers leave out a number |
| `adr.status-missing` | error | An ADR has no status |
| `adr.status-unknown` | error | The status of an ADR is not a known status |
| `adr.appendix` | error | The decisions layer has an `appendices/` folder |
| `appendix.parent-missing` | error | An appendix has no parent page |
| `appendix.unlinked` | error | The parent page does not link to the appendix |

### Indexes

| Code | Severity | Cause |
| --- | --- | --- |
| `index.page-unlinked` | error | The README of a folder does not link one of its pages |
| `index.folder-unlinked` | error, or advisory for `other/` | The README of a track does not link a folder that has content |
| `index.readme-missing` | advisory | A folder with content has no README, or a README in the manifest is missing |
| `index.readme-drift` | advisory | A README differs from its rendered hash in `.lds/manifest.yaml` |
| `index.label-stale` | advisory | An index label differs from the title of its page |

### Content

No rule in this table applies below an `other/` folder. Check does not
look for markers in code. The size rules do not apply to an appendix.

| Code | Severity | Cause |
| --- | --- | --- |
| `content.placeholder` | error | A template placeholder is still in the page |
| `content.guidance` | error | A template guidance comment is still in the page |
| `content.todo` | advisory | The page has a `TODO:` stub |
| `content.split-table` | advisory | Table rows have no header before them |
| `size.code-block` | advisory | A code block is at or above [`thresholds.code_block_lines`](config.md#thresholds) |
| `size.table` | advisory | A table is at or above `thresholds.table_rows` |
| `size.list` | advisory | A list is at or above `thresholds.list_items` |
| `user-reference.no-engineering-link` | advisory | A user reference page has no link into the engineering reference layer. The rule does not apply when the config skips that layer |

### State

| Code | Severity | Cause |
| --- | --- | --- |
| `shape.open` | advisory | `.lds/shape/manifest.yaml` exists, so a shape route is open |
| `state.updates-not-ignored` | advisory | Git does not ignore the recovery bundles in `.lds/updates/` |
| `state.updates-tracked` | advisory | Git tracks files in `.lds/updates/` |

---

## Skip codes

A skip tells what check did not examine. It is not a finding. Skips are in
the `skipped` list of the JSON report, and on stderr with `-v`.

| Code | Cause |
| --- | --- |
| `scan.symlink`, `scan.not-folder`, `scan.not-regular` | The path is a symlink, or is not the kind of file that check expects |
| `scan.too-large`, `scan.invalid-utf8` | The page is larger than 1 MiB or is not UTF-8 |
| `structure.unread` | Check could not read the page that a structure rule needs |
| `link.external`, `link.absolute`, `link.outside-root` | The link goes to a URL, an absolute path or a path outside the project root |
| `link.query`, `link.symlink` | The link has a query, or its path goes through a symlink |
| `link.line-fragment`, `link.fragment-unchecked`, `link.anchors-unknown` | Check does not resolve the fragment of the link |
| `link.image`, `link.shortcut-reference`, `link.autolink`, `link.html`, `link.unsupported` | Check does not resolve this form of link |

---

## What `--fix` changes

`--fix` changes only the user type folders and their manifest entries:

- For `layout.empty-type`, it removes the README, its manifest entry and
  the folder. The manifest must list the README. The README must have no
  edits and an empty index.
- For `index.readme-missing`, it removes the manifest entry of a type
  README that is missing from a folder with no page. It also removes the
  empty folder.

It prints one line for each change, such as
`removed docs/guides/README.md`, `removed docs/guides/` or
`removed manifest entry of docs/guides/README.md`. Then it checks again.
The findings and the exit code come from the second run.

---

## JSON report

| Field | Content |
| --- | --- |
| `schemaVersion` | `1` |
| `root` | The project root |
| `findings` | A list with `code`, `severity`, `path`, `line` and `message`. Line `0` means the whole file or folder |
| `skipped` | A list with `path`, `line`, `code` and `reason` |
| `summary` | The number of `errors` and `advisories` |
| `fixed` | A list with `code`, `action`, `kind` (`file`, `folder` or `manifest-entry`) and `path`. The field is absent when `--fix` changed nothing |

---

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | No error finding |
| `1` | An error finding (`check.findings-present`), no project (`not-found.project-root`), or an invalid config or manifest (`validation.config`, `validation.manifest`) |
| `2` | Invalid arguments |
| `3` | During `--fix`, a path that it writes became a symlink (`refusal.unsafe-path`) |
| `4` | Internal error |

---

## See Also

- [Project config](config.md)
- [Appendices](../specs/appendices.md)
- [The skill and the CLI](../architecture/skill-and-cli.md)
