# The shape route

**Date**: 2026-12-09

**Status**: accepted

---

## Overview

The shape route sorts the existing docs of a project into the layers. A
shape manifest maps line ranges of the source files to new pages. The CLI
checks the manifest, copies the ranges into the pages, and then deletes
the sources. This page gives the manifest format and the work of each
`lds shape` verb.
[ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md)
gives the rules: git as the approval, the verbatim extract, exact parity
and a separate reshape step.

**Related Documents**:

- [The fresh and shape routes](../product/routes.md): why shape is the
  default route.
- [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md): the
  template manifest.
- [ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md):
  the approval, extract, parity and reshape rules.
- [ADR-0005](../decisions/0005-one-skill-no-project-copies.md): the
  projected skill and its shape mode.
- [The skill and the CLI](../architecture/skill-and-cli.md): the
  `lds shape` verbs among the other verbs.

---

## Behavior

### Normal Flow

1. `lds shape scan` writes the `sources` of the manifest.
2. The skill drafts `entries` and `excluded`. A human reviews the
   manifest as a git diff and commits it
   ([ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md)).
3. `lds shape validate` checks the manifest (see
   [Validation Rules](#validation-rules)).
4. `lds shape extract` copies the ranges into the pages
   ([ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md)).
5. The skill reshapes the pages in a separate commit
   ([ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md)).
6. `lds shape close` closes the work (see [Close-out](#close-out)).

### Links stay verbatim

`lds shape extract` does not rewrite links, with one exception that the
next section gives. A relative link in a moved range can break, and a link into a source breaks when `lds shape close`
deletes that source.

- `lds check` reports each broken link as `link.broken`.
- The skill fixes the links in the reshape commit.
- `lds shape close` warns about each page that still links to a deleted
  source.
- `lds shape close` also warns about each line that names a deleted
  source path in plain text or in a code span (see
  [Mentions of a closed source](#mentions-of-a-closed-source)).

This keeps the extract a pure copy with exact parity. A link to a heading
in another source would need a map from headings to entries.

### Links heal on a move into other/

An entry that moves one whole source file, with no `title`, into an
`other/` folder is a straight move. The page keeps its text, but it
lands in a different folder, so `extract` rewrites its links
([ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md),
amendment of 2026-12-11):

- It rewrites each relative inline link, image link and link reference
  definition. It leaves a URL, an absolute path, a pure `#anchor` link,
  and any link in code, as they are.
- It resolves the link from the old location of the file. When the target
  is a source that this manifest moves whole, it uses the new path of that
  source.
- It writes the new path relative to the new location. It keeps any
  `#fragment` and `?query`.
- The parity check allows exactly this change. The line count stays the
  same, and every other byte stays verbatim.

`lds check` reports a link finding in a page below an `other/` folder as
advisory, because the page is history. A link finding in the `README.md`
index of an `other/` folder, which lds writes, stays an error.

### A first heading becomes the H1

An entry with no `title` can start with a heading of its own. Then
`extract` promotes that heading, so that the page has an H1 and no
second heading with the same text.

- The first non-blank line of the first range is an ATX heading deeper
  than H1, such as `## Name`.
- No other heading in the ranges is as shallow as that heading.
- No range holds a Setext heading, because the promotion does not count
  its level.
- `extract` makes that heading H1. It moves each deeper heading by the same
  number of levels. A heading in code does not move.
- The change adds and removes no line, so the parity count is the sum of
  the range lines and the separators.
- `lds shape validate` composes the page in the same way. It allows exactly
  this change, and no other change to a heading.
- With a `title`, the title rule applies and the promotion does not.
  An entry that moves one whole source file into an `other/` folder gets
  no promotion, because that move stays verbatim apart from its links.

When a range has a heading as shallow as its first heading, `extract`
leaves all headings as they are. The skill then sets a `title`, or splits
the entry.

### A table header repeats for a split table

A range that starts inside a Markdown table loses the header row of the
table. A reader then shows the rows as text. The optional `header` field
of an entry is one `{file, lines}` item, in the form of a `from` item
([ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md),
amendment of 2026-12-14).

- `lds shape extract` writes the header lines as they are. They come
  immediately before the first `from` range, with no blank line between.
  A title comes before the header.
- The header applies before the first range only. A split table must
  start the first range of the entry.
- The extract does not shift or heal the header lines. It adds them to
  the line count of the page.
- The extract does not promote a first heading when the entry has a
  header.
- The header lines stay in the entry that owns them.
- The header is part of the mapping that the extract records. A new
  header makes a new mapping.
- An entry with no `header` composes as before.
- `lds shape validate` refuses a header whose last line is not a table
  delimiter row with the cell count of its first line. It refuses a
  header that is in a code block. It refuses a header when the first line
  of the first range is not a table row with a pipe outside code spans.
  It also refuses a first line that is a header row with a delimiter row
  after it (`shape.header-invalid`). A table row needs no leading pipe.

`lds check` reports a run of pipe rows that no table header precedes
(`content.split-table`, advisory).

### Confidence is a manifest field only

There are no confidence folders.

- No `migration/` or `blackhole/` folder is ever written.
- Each manifest entry carries `confidence` (high, medium or low) and
  `reason`. Both are review aids, and they do not route content.
- The CLI computes coverage per source file, flags overlaps, and lists
  every line that no entry covers.
- The shape workspace is `.lds/shape/`. The workspace does not use the
  name `migration/`. This avoids the clash with a test project's own
  `migration/` folder.
- The old "suggest heuristic updates" output is dropped. The
  classification guidance lives in the projected skill.

**Evidence.** No adoption ever committed a `blackhole/` folder. Each shape
deleted its `.migration/` folder after the work. One adoption's guide still
describes both folders. A test project has its own `migration/` folder (a
port record), and that name clashes with the old workspace name.

### Extraction evidence

`lds shape scan` gives each new route a random ID of 64 lowercase hex
digits. A rescan keeps it. `lds shape extract` upgrades a version 1
manifest before it records the first baseline. It keeps the reviewed
entries and exclusions. Older versions of lds reject version 2.

Commit `.lds/shape/extracted.yaml` with the extracted pages and any
manifest upgrade. This version 1 evidence file holds the route ID and a
`targets` mapping by project-relative path. Each record holds:

- `origin`: `created` for a new page or `verified` for an existing exact match
- `sha256`: the hash of the composed bytes, including any link or heading changes
- `mapping`: a SHA-256 hash of the destination, title and ordered source
  ranges, including each source path and its scanned hash

`extract` writes the evidence atomically after it creates the pages and
before it updates the former IDs or indexes. If creation stops partway,
rerun `extract` before editing. It verifies exact matches without rewriting
them. A former-ID repair cannot establish a baseline for a changed page.

### Close-out

Before deleting anything, `lds shape close` checks every page. An exact
match needs no record, even on a version 1 route. A changed page needs
a record for this route with matching output and mapping hashes.
`lds shape validate` shows the matching origin separately from the page
state. The record shows that the original text reached the page. Review
the reshape diff in Git to check that the edits preserved it.

A missing page or an unverified change stops the whole close with
`refusal.shape-open`. Save edits, move conflicting pages aside and run
`lds shape extract`. Commit the baseline before reapplying edits.
Malformed evidence or evidence from another route stops the operation.
Restore the matching state or move the invalid file aside before recovery.

`lds shape close` deletes the fully covered sources and `.lds/shape/`. Git
keeps the history. ADR numbers are chosen in the manifest's `to` paths, so
the close-out does not renumber.

`lds shape close` removes `.lds/shape/` only when the folder is empty
after it deletes the evidence and manifest. When the folder holds other files, the
folder stays, and the command writes a warning.

### Mentions of a closed source

A Markdown link is not the only way to point to a source. A page, a page
below `other/`, a code comment, a script or a config file can name the
path of a source. It can do so in plain text or in a code span. After the close, such a
line points to a file that does not exist, and `lds check` cannot see it.

`lds shape close` reports these lines as advisory warnings. It does not
refuse. The sources are already in the pages, and the fix is a text edit
that the skill makes after the close.

- It reads each file that git lists, tracked or untracked and not ignored.
  Outside a git work tree it reads each file below the root, except the
  folders that start with `.`, `vendor` and `node_modules`. It skips
  `.lds/`, a file with a NUL byte, and a file over 2 MiB.
- A line counts when it names the path of a deleted source as a token, with
  the same boundary rules as the [survey](survey.md#citations): a path from
  the root, or a path from the folder of the file. The second form can
  start with `../`, as in `../../notes.md`.
- A line that a link warning already reports gets no second warning.
- Each warning has the form `<file>:<line>: names deleted <source>`. The JSON
  output lists them as `mentions`, with `file`, `line` and `source`.

`lds check` does not report them. After the close, the manifest that names
the deleted sources is gone. So `check` cannot tell a mention of a deleted
source from a path that was never a source. A check of code-span
paths that do not exist is a possible later work (see the
[backlog](../implementation/backlog.md)).

### Former IDs

A source can give its decisions or rules its own IDs, such as D12 or R8.
Code, CI files and commit messages can cite those IDs. An entry records
the former IDs of its page in `aliases`.

- When at least one entry has `aliases`, `lds shape extract` writes
  `engineering/reference/former-ids.md`. The page has one table, with
  the columns Former ID, Source and Page, and one row for each alias.
  The Source column lists the source files of the entry. The Page column
  links the page of the entry.
- The page is a plain page. It has no template, no history entry and no
  entry in `.lds/manifest.yaml`. A new page goes into the README index of
  the reference layer, as any extracted page does.
- Each run of `lds shape extract` merges the page by source. It writes one
  row for each alias of the shape manifest. It replaces the rows whose
  Source is a source of this manifest, and it keeps every other row as it
  is, in the same order. The rows of this manifest come last, in the
  order of the entries. When the manifest has no alias left, its rows go
  away and the other rows stay. After one route closes, a second route
  keeps the rows of the first.
- `lds shape extract` reads the existing page for the merge. It writes the
  page only when the page is missing, or starts with the heading
  `# Former IDs`. Any other page at that path is `refusal.target-exists`.
- `lds shape extract` never writes a changed page of an entry. When only
  the former-ID page needs work, it writes that page, and it does not
  refuse the changed pages.
  It reports each such page as `changed` (`kept <page> (changed)` in the
  text output, with the hash of the file on disk in the JSON output). It
  also writes a warning that names the pages. The warning tells the user
  to check, before `lds shape close`, that each one holds its source text.
- `lds shape close` refuses with `refusal.shape-open` when the page is
  missing or out of date. The close deletes the manifest, and the manifest
  is the only record of the aliases.
- `lds shape validate` refuses `aliases` when the config skips the
  reference layer (`shape.aliases-skipped`). It also refuses a former ID
  that two entries give (`shape.alias-duplicate`), and an entry whose
  `to` is the former-ID page.
- `lds shape validate` also warns when only some entries of a source
  have aliases (`shape.alias-partial`). The finding has the severity
  `advisory`, as in `lds check`. It never fails the run.
- The ID pattern of a text starts with the trim of the Markdown markup
  at its start: `#`, `|`, `-`, `*`, `>`, `[`, `_`, a backtick, `(`, spaces
  and tabs. Then the
  pattern is the match of `(?i)^([a-z]*)[ -]?([0-9]+([.-][0-9]+)*)`.
  The pattern is the letters, in lower case, then the number. Each run of
  digits in the number becomes `#`.
- The space or hyphen between the letters and the number is not in the
  pattern. The alias `D12` and the line `## D-13: Use Go` both give
  `d#`. `ADR-0003` and `ADR 0003` both give `adr#`. A text with no match
  has no pattern.
- The finding looks at each fresh source. For each entry with no alias, it
  reads the first non-blank line of the entry's first range in the source.
  It names the entry when that line has the pattern of an alias in the
  same source. The finding sits at the source in the manifest.
- `lds shape validate` also warns when a source looks like a decision log
  whose rows all became ADRs (`shape.adr-every-row`). For each source, it
  groups the entries by the ID pattern of their aliases. It names a group
  when the group has five entries or more and each of them goes to the
  decisions folder.
- The `shape.adr-every-row` finding has the severity `advisory` and sits
  at the source in the manifest. It never fails the run. Most rows of a long
  decision log fail the ADR test. A log with no failed row can show that
  the agent did not apply the test with care.
- An alias is one line of text. It has no `|` and no backtick, so that it
  fits a table cell. The page writes each alias in a code span, so that
  Markdown does not read it as a link or as emphasis.
- The old citations stay as they are. The table maps each one to its new
  page. A later verb can rewrite the citations and then remove the table
  (see the [backlog](../implementation/backlog.md)).

---

## Data Schema

### Shape manifest

The shape manifest is at `.lds/shape/manifest.yaml`.

```yaml
version: 2
route: "…"                     # written by scan
sources:                        # written by `lds shape scan`, never by the model
  notes/decisions.md: {sha256: "…", lines: 812}
entries:
  - id: use-sqlite
    from:                       # ordered; one item is the normal case
      - {file: notes/decisions.md, lines: 12-48}
    header: {file: notes/decisions.md, lines: 10-11}   # optional: a table header, see "A table header repeats for a split table"
    to: engineering/decisions/0001-use-sqlite.md
    title: Use SQLite for local storage   # optional; with none, a first heading becomes the H1
    confidence: high            # review aid only
    reason: chooses between alternatives; expensive to reverse
    aliases: [D12]              # optional: the former IDs of this page
excluded:
  - {file: notes/decisions.md, lines: 400-430, reason: "audit record, not a decision"}
```

### Validation Rules

**`validate`** checks four things:

- Coverage: placed lines plus excluded lines equal every line.
- No overlaps.
- No duplicate `to`. To merge several sources into one page, use
  several `from` items.
- Hash freshness: a changed source needs a new `scan`.

A blank source line needs no range. An entry can also have a `header`
(see "A table header repeats for a split table"). The header repeats
lines that another range owns, so it is no overlap and it needs no
coverage. `lds shape validate` also checks these things:

- a unique `id` for each entry
- the target path of each page
- the file name and the number of each ADR target
- the headings that a `title` shifts
- the `header` range: its file must be a source
  (`shape.source-unknown`), and it must end inside that file
  (`shape.range-invalid`)
- the form of the header and the start of the first range
  (`shape.header-invalid`)

A target can be in the `other/` folder of a track
([ADR-0007](../decisions/0007-fallback-other-folders-in-both-tracks.md)).
That ADR makes `other/` a last choice. A file that code cites does not
move whole, and neither does a file that holds a decision table.

The reshape commit can fix stale paths in an `other/` page and strip its
authority claims. It changes nothing else there.
`lds shape validate` accepts such a target, as it accepts any path below a
track root. It also accepts a `README.md` target below `other/`, such as
`docs/other/handoffs/README.md`, but not the index of `other/` itself.
`lds shape extract` adds the page to the index of that `other/` folder,
with its path below the folder. The first page creates the index README.

The README of the track links the folder: the engineering README as a last
item of its Layers list, and the user README in a sentence at its end.
A user README from an older template has no place for that sentence.
`lds template update` gives it one.

---

## Error Handling

`extract` refuses until every line of every source has a target or an
`excluded` entry with a reason. The skill and the human resolve the gaps
first. A blank source line needs no range.

---

## Integration Points

### With the survey

The [survey](survey.md) gives each Markdown file a disposition. Suppose
the survey state exists. Then `lds shape scan` with no paths scans the
`shape` and `move-other` files. It writes a whole-file entry into `other/`
for each `move-other` file.

The target follows the
[target rule](survey.md#with-the-shape-route) of the survey, and the
entry has the confidence `high`. An entry that a person or the skill
wrote for the file stays. The scan adds no entry for a file that an entry
or an exclusion names. A file with no line gets no entry.

### With the template manifest

Extracted pages get no template-manifest entry
([ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)),
because no template rendered them.
