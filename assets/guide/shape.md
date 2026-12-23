# lds guide: shape existing docs

Use this guide to sort existing Markdown into the layers. You draft a
manifest that maps source lines to pages. The user approves it with a
commit. lds copies the lines. Then you reshape the pages.

## When to propose it

Propose the shape route when the project has Markdown outside the
tracks, or a mixed page such as a decision log. The user can decline.
Then add pages with `lds asset guide/create.md` instead.

## Steps

1. Record the sources with `lds shape scan <path>...`. A path is a file
   or a folder. lds writes `.lds/shape/manifest.yaml`. Never edit its
   `route` or `sources` by hand. When `lds survey` ran and gave dispositions, run
   `lds shape scan` with no path. It scans each `shape` and `move-other`
   file, and writes a whole-file entry into `other/` for each
   `move-other` file. To drop a source, set its survey disposition to
   `stay` or `ignore`, then run `lds shape scan --remove <path>`.
2. Read each source, and every item in it. Do not decide from a heading.
   Draft `entries` and `excluded` in the manifest. Use the layer table,
   the ADR test and the authority order in `lds asset guide/create.md`.
   Give each fact one page. A user page never holds the only copy of a
   fact, except install detail for users. A how-to section that holds spec facts goes to specs, and the
   user page links it. These checks help:
   - A heading such as "Decisions" does not make an ADR. Apply the ADR
     test to the text of each item.
   - A choice passes when a later entry amends it, or when a test or
     many code comments enforce it.
   - A dated snapshot, such as "facts verified on …", is history. So is
     a rule that the status line or a later entry overrides. Send it to
     `other/`, or write it as present fact after you check the repo.
   - Search code, config and CI for the IDs and the numbered steps that
     the source defines (see "aliases" below).
   - Keep any legend or convention from an intro on the decisions
     README or a conventions page before you exclude the intro.
   - Keep the case of a file name when you move a page that code cites
     by name, or fix those citations.
3. Run `lds shape validate`. Fix each error finding, and run it again
   until none remain. Check each advisory finding: one can be a false
   match. Give an alias only when code or commits cite the ID.
4. Stop. The user reviews the manifest in the git diff and commits it.
   The commit is the approval. Do not extract before the user commits
   the manifest.
5. Run `lds shape extract`. It copies the ranges and verifies exact matches.
   Commit `.lds/shape/extracted.yaml` and any shape manifest upgrade with
   the pages and the README updates. Never edit the evidence by hand.
6. Run `lds check`. Its findings are the work list for the reshape pass.
7. Reshape the pages, and commit them in a separate commit (see
   "Reshape" below).
8. Before close, search for what the close breaks (see "Before close").
9. Run `lds shape close`. It deletes the sources, evidence and shape manifest.
   It warns about each link to a deleted source, and about each line that
   names one in text or in a code span. Fix each warning.
10. Run `lds check`. Fix each `link.broken` finding. Commit the
    deletions and the fixes.

## The manifest

```yaml
version: 2
route: "…"          # keep the ID that scan wrote
sources:            # lds shape scan writes this node
  notes/decisions.md: {sha256: "…", lines: 120}
entries:
  - id: use-sqlite
    from:
      - {file: notes/decisions.md, lines: 12-48}
    to: engineering/decisions/0007-use-sqlite.md
    title: Use SQLite for local storage
    confidence: high
    reason: "expensive to reverse: the stored data must migrate"
    aliases: [D12]   # optional: the former ID, if code or commits cite it
  - id: glossary
    from:
      - {file: notes/decisions.md, lines: 50-80}
      - {file: notes/terms.md, lines: 1-40}
    to: engineering/product/glossary.md
    confidence: medium
    reason: defines the product terms
excluded:
  - {file: notes/decisions.md, lines: 81-95, reason: "meeting log, no lasting fact"}
```

An entry has these fields:

- `id`: a unique slug, such as `use-sqlite`.
- `from`: one or more ranges, `A-B` or `A`, in order. Several items
  merge the ranges into one page, with one blank line between them.
- `to`: the path of the new page. Each entry has its own `to`.
- `title`: optional. It adds an H1. It shifts the headings so that the
  shallowest becomes H2. A range with a Setext heading cannot take a
  title. With no `title`, a range that starts with its own heading, alone
  at the shallowest level, gets that heading as the H1. Then do not set a
  `title`, because the page would repeat the heading.
- `confidence`: `high`, `medium` or `low`.
- `reason`: why the range goes to this layer.
- `header`: optional. One `{file, lines}` item, as in `from`. The header
  row and the separator row of a table go before the first range in the
  page. That range must start with the first row of the split table. The
  lines stay in the entry that owns them, so the header is no overlap.
- `aliases`: optional. The former IDs of the page, such as `D12`, when
  the source gave its decisions or rules IDs and code or commits cite
  them. Give every entry that has a former ID its alias, whatever its
  layer. `lds shape extract` writes
  `engineering/reference/former-ids.md` from the aliases, with one row
  for each. A run keeps the rows of other sources. Use it only when the
  project uses the reference layer.

Follow these rules:

- `lds shape validate` warns (`shape.alias-partial`) when some entries of
  a source have aliases and other entries with the same ID pattern have
  none. Give the missing aliases.
- `lds shape validate` warns (`shape.adr-every-row`) when five or more
  entries with one ID pattern all go to the decisions folder. Give each
  row the ADR test again, with care. Do not satisfy the warning by moving
  one row.
- When a `reason` or a `title` holds a comma or a colon, quote it. In a
  flow mapping `{…}`, a comma ends the value.
- Every non-blank source line must be in exactly one range. A blank
  line needs no range. Two ranges must not share a line.
- When a line has no place in the docs, exclude it with a reason.
- `confidence` and `reason` help the user review the manifest. They do
  not change where the lines go.
- For an ADR, choose the number in the `to` path, as
  `NNNN-<slug>.md`. Start after the highest number in the decisions
  folder. Never use a number again.
- Write each `to` page in a track, not in a `migration/` folder or a
  folder for each confidence level.
- Work by section, not by file. Give each section the layer where its
  facts belong. One file often feeds several layers.
- Write an `other/` target as `<track root>/other/<slug>.md`.
  `lds shape extract` creates the `other/` README. `lds init` does not.
- `other/` is a last choice (ADR-0007). Read the whole file first. When
  it holds a lasting fact, give that fact its layer, and send only the
  session-only lines to `other/`. Move a file whole only when it has no
  lasting fact, such as a handoff note. Never move whole a file
  that code cites by name, by a rule number or by an ID, or that holds a
  decision table. A journal with no lasting fact can go whole.
- A range must not cut a table from its header. Keep one table in one
  entry. When the rows go to different entries, give each later entry a
  `header` that names the header row and the separator row. Then
  `lds shape extract` repeats them. `lds shape validate` refuses a
  header that is not a header row and a delimiter row with the same
  number of cells (`shape.header-invalid`). `lds check` reports pipe
  rows that have no table header before them (`content.split-table`).
- A numbered decision table or log: give each row the ADR test in
  `lds asset guide/create.md`. A row that passes becomes an ADR. A row
  that fails goes to the page of its subject, not to a leftover log.
  Expect most rows of a long log to fail.
  - Do not keep the row numbers as ADR numbers. The ADRs take the next
    free numbers.
  - When code cites the row IDs, give each entry its former IDs in
    `aliases`, whatever its layer. The former-ID page then maps `D22` to
    a spec as well as it maps `D7` to an ADR.
  - In the `reason` of an ADR entry, name the test item and the fact
    that meets it: the cost to reverse, the rule and the parts that obey
    it, the norm that it breaks, or the option that it rejects.
  - When a row that fails amends a row that passes, keep a note for
    the ADR. The row goes to its subject page. At the reshape, record
    the change on the ADR, by the ADR change policy of
    `lds asset guide/create.md`. In an amendment, link that page.

## Reshape

The extract commit keeps the copied lines intact. The reshape commit shows
each change that you make to them. Preserve the content, and do not
summarize it.

If `lds shape validate` reports a changed page without a matching baseline,
save the edits and move the page aside. Run `lds shape extract` again.
Commit the baseline before you reapply the edits. Keep unrelated pages
separate. Never replace the extracted page with an unrelated file.

- Move each page toward its layer's template. Read the template with
  `lds asset templates/<name>.md`. The config gives the name for each
  layer.
- Keep every fact. You can move text, add headings and fix the
  grammar. Do not remove a fact.
- When a fact is missing, write a `TODO:` stub. Do not invent a fact.
- An ADR page holds bare lines after extract. Render the ADR template,
  move the lines in, and set the status. Take the date from the entry
  text, or from `git log -S '<heading>'` on the source. Write `TODO:`
  only when both give none. Write a `TODO:` for the decision makers.
- Keep the choice and its reasons in the ADR. A long entry with field
  tables, flows or option lists moves those parts to a spec or a
  reference page. Link it from the ADR. Record a later, dated change by
  the ADR change policy of `lds asset guide/create.md`. It selects an
  amendment or a new ADR. Write `TODO:` for an author or an approver that
  the source does not name.
- Fix the links that point to a source or to an old heading. A link to
  `<source>#<anchor>` breaks at close: point it to the page that holds
  the heading.
- Remove tracker tags and source section numbers from the headings.
- Point each link of the root README to a source at its new page. When
  you follow `lds asset guide/setup.md`, trim the README later, at its
  step 8. Otherwise trim it here by the rules of that step. Keep a short
  intro, the install and setup, and links to the pages. Trim it only
  after its layer facts are in pages. Never delete it.
- Check the status line of each plan against the code. Set the status
  that the code shows.
- In a page below `other/`, fix each stale path to a moved or closed
  page. Remove each claim of authority, such as "this file is the design
  of record", and move a standing instruction to the page that owns the
  fact. Change nothing else.
- Do not add a comment that names the source. The manifest and the
  commits record the origin.

## Before close

Close deletes the sources. Fix every pointer to them first, in the
reshape commit or a commit after it.

- Search the code, the config, the assets and the files that stay for
  the base name and the folder path of each source, and for each former
  ID. `lds survey` finds many of these, and the close warnings find the
  rest. Fix every match.
- Give `aliases` to each entry that has a former ID, so that the cited
  ID still maps to a page.
- Open the target page of each rewritten citation, and check that it
  holds the cited fact. A step can move to another page.
- Rewrite an in-source reference such as "§3" or "see step 9" to a link
  or to plain text.

## Do not

- Do not summarize or drop content during the extraction.
- Do not write a `migration/` folder or a confidence folder.
- Do not edit a source between `lds shape scan` and `lds shape close`.
  `lds shape validate` reports a changed source as stale. When a source
  must change, run `lds shape scan` again and fix the ranges.
