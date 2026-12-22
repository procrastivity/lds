# ADR-0007: Fallback other folders in both tracks

**Status**: accepted

**Date**: 2026-12-11

**Decision-Makers**: Beau Simensen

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

The evaluation runs on a small test project and two medium ones tested
this decision (see [Evidence](#evidence)). They kept the folders and the
idea of a last choice. They showed that the setup guide let an agent move a
live file whole, so this decision says more about what can move whole.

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
  type. Only the rest of the file can move to `other/`. This holds for
  the survey disposition `move-other` too: the skill reads the file
  first, and only a file with no lasting fact moves whole.
- A file that code cites by name, by a rule number or by an ID, or that
  holds a decision table, never moves whole. The skill shapes its lasting
  parts into the layers and the user types. Only its session-only rest goes
  to `other/`.
- A page in `other/` holds no authority. It is not in the authority order.
  When it conflicts with a page in a layer or a user type, the other page
  is correct.
- A page in `other/` is never a live entry point for agents. No "read
  first" file, rule file or instruction file lives there. When a file is
  such an entry point, its rules go to a layer page, and the entry point
  links that page. Code and docs can cite a page in `other/`, for example
  an evidence record. Such a citation gives the page no authority.
- Each `other/` folder gets a plain README index that lists its pages.
  The track README links the `other/` folder when the folder has pages.

The extract stays verbatim. The reshape commit is the place to correct an
`other/` page:

- It can fix a stale path in an `other/` page: a path to a moved page, a
  closed source or a renamed folder, in plain text or in a code span. A
  verbatim move freezes such paths inside the page, and the sources of
  the paths are gone after `lds shape close`.
- It can remove or rewrite a claim of authority in an `other/` page, such
  as "this file is the design of record". The claim contradicts the
  `other/` README.
- It changes nothing else in the page.

This agrees with ADR-0004. Its verbatim rule binds `extract`, and the
reshape is a separate commit whose diff shows each change. The link
healing of the amendment of 2026-12-11 is the one change that `extract`
makes itself. It fixes a relative link, because that link breaks at once.
A path in text breaks only when the source goes, at `lds shape close`. So
the reshape fixes it, and `lds shape close` lists each remaining mention.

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

- The evaluation runs on the large test projects are still to do. They
  test the changed guide. A later change to this decision follows the ADR
  change policy.

---

## Evidence

The evaluation runs used a cold agent session on a copy of three test
projects: one small and two medium. They found these things:

- The folder did its job. Most files that went to `other/` were history
  with no lasting fact: verification records, seed cards for past sessions,
  and a feedback list for another project. The folder kept them without a
  forced layer.
- A session handoff note was a bad use. It was a live "read first" file with
  numbered decisions, numbered rules that code cites, a backlog of open
  work and operating rules. The guide said "such as a handoff note", and
  the runner moved it whole. The `other/` README then called it history,
  which was false. The verbatim move also froze stale paths inside it.
- A code comment cited an evidence record in `other/`. That was fine,
  and the link fix was simple.
- The advisory link check for `other/` pages let the close finish. The
  agent fixed the pages by hand.
- The evaluation neither confirmed nor refuted the rationale for a folder
  in both tracks. In one project the only non-user material in `docs/` was
  design records, and all of it went to engineering.

## Notes

- Related to [ADR-0004](0004-reviewed-manifest-and-mechanical-extract.md):
  a move into `other/` is a shape entry that covers the whole file.
- The [survey spec](../specs/survey.md) gives the `move-other`
  disposition, which sends a file to `other/`.

## Amendments

### 2026-12-11 - Accepted with four new rules

**Author**: Beau Simensen · **Approved by**: Beau Simensen

The status is `accepted`, after the evaluation runs on a small
test project and two medium ones. The Decision section has four new rules:

- The last choice binds `move-other`.
- A file that code cites, or that holds a decision table, never moves whole.
- The reshape commit can fix stale paths and strip authority claims in
  `other/` pages.
- No `other/` page is a live entry point.
