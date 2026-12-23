# The skill and the CLI

**Date**: 2026-12-09

**Status**: accepted

---

## System Context

### Overview

lds splits the work by kind. The projected skill does judgment, and the
CLI does mechanics. [ADR-0001](../decisions/0001-restart-lds.md) holds
this split.

---

## Containers

### Container Descriptions

- **The projected skill does judgment**
  ([ADR-0005](../decisions/0005-one-skill-no-project-copies.md)). It has
  one router and these modes: setup, shape, create, drift, refine and
  accuracy. Each mode's guide is loaded with `lds asset guide/<mode>.md`.
  The setup, shape, create and drift modes have guides. The refine and
  accuracy modes have none yet. The setup mode starts with `lds survey`,
  and proposes the init choices before it runs `lds init` ([routes](../product/routes.md)).
- **The CLI does mechanics.** Its verbs are the key components below.

---

## Key Components

### CLI verbs

- `init`: write `.lds/config.yaml` (track roots, and each layer's
  template or `skip`), and scaffold the tracks with READMEs that explain
  what goes where. A user type folder gets its README only when it has a
  page or a subfolder, or already has a README. A fresh `init` makes
  none. `new` and `shape extract` make it with the first page
  ([routes](../product/routes.md),
  [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md) and
  [layers](../product/layers.md)).
- `new <kind> <title>`: render a page from the selected template, with ADR
  numbering and an index link, and record it in the manifest
  ([ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)).
  `new appendix <page> <title>` creates an appendix
  ([appendices](../specs/appendices.md)).
- `check`: links and anchors, structure (pages in the right layer, ADR
  numbering and status, appendix parents), pages missing from the index,
  unfilled guidance and placeholders, recorded READMEs that are missing,
  edited or hold a stale index label, old `maintenance/` copies, and
  advisory size thresholds. It does not report a stale page entry in the
  manifest. It also reports an empty user type folder. Only `--fix`
  writes. It removes such a folder only when its README has a manifest
  entry. The README must have no edits and an empty index
  ([ADR-0002](../decisions/0002-embedded-templates-and-manifest.md),
  [ADR-0005](../decisions/0005-one-skill-no-project-copies.md) and
  [appendices](../specs/appendices.md)). The
  [check reference](../reference/check.md) lists the finding codes.
- `asset <path>`: resolve a template or guide (project, then user, then
  share, then embedded) and print it with its source.
- `asset export <path>`: write raw defaults to the project or user level
  without overwriting files. Rendering retains non-embedded merge bases
  ([export and recovery](../specs/asset-export.md),
  [ADR-0006](../decisions/0006-retain-override-bases.md)).
- `asset update <asset>...`: update named recorded raw exports from shipped
  defaults at project or user scope. Retain raw recovery inputs before
  replacement. Refuse edits without `--force`
  ([asset update](../specs/asset-update.md)).
- `template update <page>...`: apply the current version of each named
  page's recorded template. Select one destination with `--template`, or
  supply per-page variable operations with `--migration`. Preview with
  `--dry-run`, retain recovery bundles before replacement, and refuse
  edited pages without `--force`
  ([template update](../specs/template-update.md)). A three-way merge
  is the stretch goal
  ([ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)).
- `survey`: list the Markdown files of a project, suggest a kind for
  each, record the files that cite them, and print the next step. It
  resumes from its state on each run ([survey](../specs/survey.md)).
- The shape route: `shape scan`, `validate`, `extract` and `close`
  ([shape route](../specs/shape-route.md) and
  [ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md)).
- The standard toolsmith verbs: install, uninstall, doctor, manifest and
  version.

These verbs now exist with fixed names (`lds --help` and
`lds shape --help`): `init`, `new` (also `new appendix`), `check`,
`asset` (also `asset export` and `asset update`), `survey`,
`shape scan`, `shape validate`, `shape extract`, `shape close`,
`install`, `uninstall`, `doctor`, `manifest`, `version` and
`template update`.

---

## Related Documents

- [ADR-0001](../decisions/0001-restart-lds.md): the restart, and the split
  between the skill and the CLI.
- [ADR-0005](../decisions/0005-one-skill-no-project-copies.md): one
  projected skill that loads its guides.
- [Vision](../product/vision.md)
