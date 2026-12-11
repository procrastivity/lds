# The skill and the CLI

## Architecture

Split the work by kind. The verb names below are working names. Fix them
when you decide the verb surface.
- **The projected skill does judgment** (decision 6). It has one router and
  these modes: setup, shape, create, drift, refine and accuracy. Each mode's
  guide is loaded with `lds asset guide/<mode>.md`.
- **The CLI does mechanics:**
  - `init`: write `.lds/config.yaml` (track roots, and each layer's template
    or `skip`), and scaffold the tracks with READMEs that explain what goes
    where (decisions 1–3).
  - `new <kind> <title>`: render a page from the selected template, with ADR
    numbering and an index link, and record it in the manifest (decision 2).
    `new appendix <page> <title>` creates an appendix (decision 7).
  - `check`: links and anchors, structure (pages in the right layer, ADR
    numbering and status, appendix parents), pages missing from the index,
    unfilled guidance and placeholders, stale manifest entries, old
    `maintenance/` copies, and advisory size thresholds (decisions 2, 6
    and 7).
  - `asset <path>`: resolve a template or guide (project, then user, then
    share, then embedded) and print it with its source.
  - Template export and update: write raw defaults to the project or user
    level, and update unmodified files. A three-way merge is the stretch
    goal (decision 2).
  - The shape route: `shape scan`, `validate`, `extract` and `close`
    (decisions 4 and 5).
  - The standard toolsmith verbs: install, uninstall, doctor, manifest and version.
