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
   `sources` by hand. When `lds survey` ran and gave dispositions, run
   `lds shape scan` with no path. It scans each `shape` and `move-other`
   file, and writes a whole-file entry into `other/` for each
   `move-other` file.
2. Read each source. Draft `entries` and `excluded` in the manifest.
   Use the layer table, the ADR test and the authority order in
   `lds asset guide/create.md`. Give each fact one page. A source
   heading such as "Decisions" does not make an ADR. Apply the ADR test
   to each item under it.
3. Run `lds shape validate`. Fix each finding, and run it again until
   it reports none.
4. Stop. The user reviews the manifest in the git diff and commits it.
   The commit is the approval. Do not extract before the user commits
   the manifest.
5. Run `lds shape extract`. It copies the ranges into the pages. Commit
   the pages and the README updates.
6. Run `lds check`. Its findings are the work list for the reshape pass.
7. Reshape the pages, and commit them in a separate commit (see
   "Reshape" below).
8. Run `lds shape close`. It deletes the sources and the shape manifest.
   It warns about each link to a deleted source.
9. Run `lds check`. Fix each `link.broken` finding. Commit the
   deletions and the link fixes.

## The manifest

```yaml
version: 1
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
  title.
- `confidence`: `high`, `medium` or `low`.
- `reason`: why the range goes to this layer.
- `aliases`: optional. The former IDs of the page, such as `D12`, when
  the source gave its decisions or rules IDs and code or commits cite
  them. `lds shape extract` writes `engineering/reference/former-ids.md`
  from the aliases, with one row for each. A run keeps the rows of other
  sources, so a second route keeps the rows of the first. Use it only when
  the project uses the reference layer.

Follow these rules:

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
- Keep a long journal, such as a handoff log, as one whole file in the
  `other/` folder. Do not sort it by section.

## Reshape

The extract commit holds only copied lines. The reshape commit shows
each change that you make to them. Preserve the content, and do not
summarize it.

- Move each page toward its layer's template. Read the template with
  `lds asset templates/<name>.md`. The config gives the name for each
  layer.
- Keep every fact. You can move text, add headings and fix the
  grammar. Do not remove a fact.
- When a fact is missing, write a `TODO:` stub. Do not invent a fact.
- Fix the links that point to a source or to an old heading.
- Fix the citations from code and config in this commit. Code, CI files
  and scripts can name a source path or a former ID. Point each one to
  the new page.
- Trim the root README to a short intro with links to the pages. Trim
  it only after its layer facts are in pages. Never delete it.
- Check the status line of each plan against the code. Set the status
  that the code shows.
- Remove tracker tags from the headings, such as a ticket number.
- Do not add a comment that names the source. The manifest and the
  commits record the origin.

## Do not

- Do not summarize or drop content during the extraction.
- Do not write a `migration/` folder or a confidence folder.
- Do not edit a source between `lds shape scan` and `lds shape close`.
  `lds shape validate` reports a changed source as stale. When a source
  must change, run `lds shape scan` again and fix the ranges.
