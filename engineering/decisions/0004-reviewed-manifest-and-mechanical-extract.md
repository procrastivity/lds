# ADR-0004: Shape existing docs through a reviewed manifest and a mechanical extract

**Status**: accepted

**Date**: 2026-12-09

**Decision-Makers**: Beau Simensen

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

## Amendments

### 2026-12-11 - A moved whole file gets its links rewritten

**Author**: Beau Simensen · **Approved by**: Beau Simensen

One exception to the verbatim copy. An entry can move one
whole source file, with no `title`, into an `other/` folder
([ADR-0007](0007-fallback-other-folders-in-both-tracks.md)). Then
`extract` rewrites each relative link and image link of the page, so
that the link keeps its target. An unchanged link would break, because
the page is in another folder.

The change touches only the link target. It keeps any `#fragment` and
`?query`. Parity still counts lines, and the count does not change.
Every other byte stays verbatim. The
[shape route](../specs/shape-route.md#links-stay-verbatim) gives the rule.

### 2026-12-11 - A first heading becomes the H1

**Author**: Beau Simensen · **Approved by**: Beau Simensen

A second exception to the verbatim copy. An entry with no
`title` can start with a heading of its own. That means the first
non-blank line of its first range is an ATX heading deeper than H1. No other
heading in the ranges is as shallow, and no range holds a Setext heading. In that case `extract` makes the
heading the H1 of the page, and it moves the deeper headings by the same
number of levels.

The evaluation runs showed the alternative. With no title, the page had
no H1. With a title, the H1 repeated the heading.

This change adds and removes no line, so the parity count does not change.
`lds shape validate` composes the page the same way, so it allows exactly
this change. An entry that moves one whole source file into an `other/`
folder does not get it, because that move stays verbatim apart from its
links. The [shape route](../specs/shape-route.md#a-first-heading-becomes-the-h1)
gives the rule.

### 2026-12-14 - An entry can repeat a table header

**Author**: Beau Simensen · **Approved by**: Beau Simensen

One more exception. An entry can have a `header`. It is one
range of lines in a source, such as the header row and the delimiter row
of a table. Then `extract` writes those lines first in the page, after
any title, and before the first range. The lines stay verbatim, with no
blank line between them and the range.

The lines repeat lines that another entry owns, so they are not an
overlap and need no coverage. Parity adds the header lines to the line
count. An entry with a header gets no H1 promotion. The
[shape route](../specs/shape-route.md#a-table-header-repeats-for-a-split-table)
gives the rule.

### 2026-12-22 - Aliases and the former-ID page

**Author**: Beau Simensen · **Approved by**: Beau Simensen

This amendment adds to two parts of the Decision: "an entry has five
fields", and "It refuses to overwrite an existing file."

An entry can have `aliases`: the former IDs of its page, such as `D12`.
When an entry has aliases, or the former-ID page holds rows of the
sources of the manifest, `extract` writes
`engineering/reference/former-ids.md`. The page has one table with the
columns Former ID, Source and Page. `extract` merges the page by source.
It replaces the rows whose Source is a source of the manifest, and keeps
every other row.

Apart from the README indexes and `.lds/manifest.yaml`, the former-ID
page is the one existing file that `extract` writes again. A file at that
path that does not start with `# Former IDs` is still a refusal. The
[shape route](../specs/shape-route.md#former-ids) gives the rules.
