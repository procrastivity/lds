# ADR-0007: Fallback other folders in both tracks

**Status**: proposed

**Date**: 2026-12-11

Related to [ADR-0004](0004-reviewed-manifest-and-mechanical-extract.md).

## Context

The shape route sorts existing Markdown into the layers and the four user
types. Some files fit no layer and no type. A survey of six test projects
found these files in each project:

- session handoff notes and seed cards for past agent sessions
- verification and evidence records
- feedback notes for another project
- notes on a single host or a single dogfood run

These files are history, not the design of record. Each of them can
still hold a fact that a layer needs. Before this decision, a shape
manifest had two choices for such a file:

- Exclude its lines. `lds shape close` then deletes the source, and only
  git keeps the text.
- Force the file into a layer. The layer then holds history that is not
  authority, for example a stale plan as an `implementation` page.

The test projects also keep design records in `docs/`. A design record and
user docs can be in the same `docs/` folder, so a fallback in the user
track alone is not sufficient.

## Decision

Each track gets one fallback folder named `other/`:

- `docs/other/` in the user track
- `engineering/other/` in the engineering track

A file that fits no layer and no user type moves into the `other/` folder
of its track as a straight move. The file keeps its path below the old
folder. For example, `docs/handoffs/2026-11.md` moves to
`docs/other/handoffs/2026-11.md`. The move is a shape entry that covers
the whole file, so it keeps the verbatim extract of ADR-0004. The one
change is in the relative links of the page: `extract` rewrites them so
that they keep their targets (see the amendment of 2026-12-11 in
ADR-0004).

The `other/` folders are a last choice:

- The skill first shapes the ranges of a file that fit a layer or a user
  type. Only the rest of the file can move to `other/`.
- A page in `other/` holds no authority. It is not in the authority order.
  When it conflicts with a page in a layer or a user type, the other page
  is correct.
- Each `other/` folder gets a plain README index that lists its pages.
  The track README links the `other/` folder when the folder has pages.

`lds check` accepts `engineering/other/` as a known folder. It does not
apply the layer rules or the template rules to the pages in it.

## Consequences

### Positive

- The shape route can close without a forced choice between deleting
  history and putting it into a layer.
- The history stays in the repository, and git keeps its path history
  across the move.

### Negative

- An `other/` folder can grow large, because most projects have many
  handoff notes.
- A fact that stays only in `other/` has no canonical page. The skill
  must shape that fact out first.

### Neutral

- The user can change the fallback after the evaluation runs on the
  test projects. This ADR stays `proposed` until those runs end.

---

## Notes

- Related to [ADR-0004](0004-reviewed-manifest-and-mechanical-extract.md):
  a move into `other/` is a shape entry that covers the whole file.
- The [survey spec](../specs/survey.md) gives the `move-other`
  disposition, which sends a file to `other/`.

## Amendments
