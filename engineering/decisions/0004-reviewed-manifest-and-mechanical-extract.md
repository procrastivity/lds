# ADR-0004: Shape existing docs through a reviewed manifest and a mechanical extract

**Status**: accepted

**Date**: 2026-12-09

## Context

The shape route sorts a project's existing docs into the tracks
([routes](../product/routes.md)). A human must approve where each line
goes, and no content may be lost. [ADR-0001](0001-restart-lds.md) makes
git the review boundary, with no typed confirmations. lds-old's migration
checked line counts with a ±10% variance. It also had `transform`,
`summarize`, `field_mappings`, per-layer manifest copies, summaries and
warnings.

## Decision

lds shapes existing docs through a shape manifest that a human reviews
in git, and a mechanical extract. Git is the approval. The manifest lives
at `.lds/shape/manifest.yaml`. It is YAML, and an entry has five fields.
The [shape route](../specs/shape-route.md) gives the format, and the
`validate` and `close` steps.

- **The division of work:**
  - `scan` (CLI) writes `sources`.
  - The skill drafts `entries` and `excluded`.
  - A human reviews the manifest as a git diff and commits it. The commit
    is the approval, so there are no status, review-log or approval
    fields.
- **`extract`** copies the ranges verbatim. It joins several `from` items
  with one blank line. Its only transform: `title` adds an H1 and shifts
  the headings so the shallowest becomes H2. It refuses to overwrite an
  existing file.
- **Exact parity.** For each target, the output lines must equal the
  range lines, plus the separators, plus the title lines.
- **No attribution comments** in pages. The manifest and the commit
  message record the origin.
- **Reshape is a separate step.** Normalizing a page to its layer's
  template is a skill pass after extraction, under "preserve, don't
  summarize". It goes in its own commit, so the diff shows exactly what
  changed.

## Consequences

### Positive

- Exact parity replaces the old ±10% variance.
- The manifest needs no status, review-log or approval fields.
- The reshape diff shows exactly what changed in each page.

### Negative

- An extracted page does not follow its layer's template until the
  reshape pass.

### Neutral

- lds drops lds-old's `transform`, `summarize`, `field_mappings`,
  per-layer manifest copies, summaries and warnings.
