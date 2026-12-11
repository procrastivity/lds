# LDS next steps: the page templates and `lds new` — plan

## Context

PR #2 is merged: lds has `check`, `asset` and `init`, the README templates,
a catalog with 14 page-template names pinned as unported, and its own
scaffolded READMEs. The brief's order is `check`, `init`, `new`, then the
shape route. This plan builds `new` and ports every page template, so
backlog items "Port the page templates" and "`new` updates a README's
index and its manifest entry" can leave the backlog.

Brief, architecture: "`new <kind> <title>`: render a page from the selected
template, with ADR numbering and an index link, and record it in the
manifest (decision 2). `new appendix <page> <title>` creates an appendix
(decision 7)." Decision 11 adds the user-track kinds.

The user settled these on 2026-12-10:
- **Kind names: singular nouns** (item A).
- **Several templates for each layer**: the config's template is the
  layer's default, and `--template` picks another template of the same
  layer for one page. The config format does not change.
- **A README that a person changed**: `new` writes the page, keeps the
  README as is, and prints a warning that names it. Exit 0. `check` then
  reports the page as unlinked.
- **Placeholders**: `new` fills only `{{title}}`, `{{date}}` and
  `{{number}}` (and the appendix's parent link). Every other lds-old
  placeholder becomes a `<!-- lds: … -->` guidance comment, which `check`
  reports as an error until a writer replaces it.

## Rules for the work

Same as the init plan:
- Work on the branch `feat/new`. Push it, and open one pull request into
  `main`. Do not merge it. Do not push `main`.
- Give each step and slice to a subagent, and review its diff before the
  next one.
- Run Go, `make` and `toolsmith check` in `nix develop`. Commit inside
  `nix develop --command`, so the hooks have their tools.
- When a choice comes up that this plan does not settle: keep the brief's
  and this plan's decisions, record the choice in the PR under "Choices
  made without the user", and continue.
- The brief and the earlier plans stay as is.
- Ask the user before any action outside this repository. When the user
  is not available, list it as a PR follow-up.
- Test projects are private: keep their names and content out of the
  public PR.

## Settled for this plan

- **A. Kinds.** `lds new <kind> <title>`:

  | Kind | Folder | File | Templates |
  |---|---|---|---|
  | `decision` | decisions layer | `NNNN-<slug>.md` | the layer's catalog (`adr-*`) |
  | `product` | product layer | `<slug>.md` | `prd-lean`, `prd-epic-based` |
  | `comparison` | product layer | `<slug>.md` | `product-comparison` only |
  | `roadmap` | product layer | `<slug>.md` | `product-roadmap` only |
  | `architecture` | architecture layer | `<slug>.md` | the layer's catalog |
  | `spec` | specs layer | `<slug>.md` | the layer's catalog |
  | `reference` | reference layer | `<slug>.md` | the layer's catalog |
  | `behavior` | behaviors layer | `<slug>.feature` | `behavior-gherkin` |
  | `implementation` | implementation layer | `<slug>.md` | the layer's catalog |
  | `getting-started` | `<user>/getting-started/` | `<slug>.md` | `user-getting-started` |
  | `guide` | `<user>/guides/` | `<slug>.md` | `user-guide` |
  | `explanation` | `<user>/explanation/` | `<slug>.md` | `user-explanation` |
  | `user-reference` | `<user>/reference/` | `<slug>.md` | `user-reference` |
  | `readme` | project root | `README.md` | `root-readme` |
  | `appendix` | `<layer>/appendices/<page-base>/` | `<slug>.md` | `appendix` |

  - A layer kind uses the config's template, or `--template <name>` from
    that layer's catalog list. `--template` on any other kind is
    `validation.selection`.
  - The layer folder is `Config.LayerDir` (it honours a moved layer).
  - A kind whose layer is `skip` is `refusal.layer-skipped`. A user kind
    with no user track is `refusal.no-user-track`.
  - Fixed lds-old file names (`vision.md`, `tech-stack.md`, `cli.md`,
    `comparison.md`) are skill guidance, not CLI rules. `--slug` sets the
    file name when the title does not give the wanted one.
- **B. Title and slug.** The title is one line: no control characters,
  no `{{` and no `<!--` (else `validation.title`). The slug: lowercase
  the title, keep `a-z` and `0-9`, change every other run of characters
  to one `-`, and trim `-` at both ends. It must match check's ADR slug
  pattern `[a-z0-9]+(-[a-z0-9]+)*`. An empty slug is `validation.title`,
  with a hint to use `--slug`. `--slug` must match the same pattern.
- **C. ADR number.** The highest `NNNN-` prefix in the decisions folder,
  plus one, four digits, zero-padded. Gaps are never filled (lds-old:
  "Never reuse numbers"). `0000` is never chosen.
- **D. Date.** `{{date}}` is today in local time, `YYYY-MM-DD`, or
  `--date`. The verb reads the clock, and the value is a recorded var, so
  `Render` stays pure (decision 2).
- **E. Port rules.** Each lds-old page template becomes plain Markdown
  (Gherkin for `behavior-gherkin.feature`) under `assets/templates/`:
  1. Keep the source's section outline (H1, H2, H3), in order.
  2. H1: `# ADR-{{number}}: {{title}}` for ADRs, `# {{title}}` for the
     others. The fixed product-extra titles become `# {{title}}` too.
  3. Header fields, as lds's own ADR shows them: `**Status**: proposed`
     for ADRs, `**Status**: draft` for other pages that have a status,
     `**Date**: {{date}}`. Drop `Version`, `Generated` and the free-text
     fields (`Decision-Makers`, `Author(s)`) into guidance.
  4. Replace each lds-old placeholder, or each group of numbered
     placeholders (`option_1…3`, `persona_1…2`, `error_1…5`), with one
     `<!-- lds: … -->` comment that says what to write. A repeated
     numbered block becomes one example block in the comment, not copies.
     A heading whose text is only a placeholder becomes guidance that
     says to add one heading per item.
  5. No guidance or placeholder inside a code fence (check does not see
     it there). Put the guidance before the place where the fence goes,
     and leave the fence out.
  6. Drop the ADR change-policy comment and the `> **File Location**`
     blockquotes (`new` decides the path). The policy goes to the
     skill's create guide (backlog).
  7. No fixed links to other layers or tracks, because the folders can
     move. "Related documents" sections become guidance. Fix nothing
     else in the content.
  8. Guidance text is written in the STE light register and checked with
     `ste9 lint --mode register`.
  9. Gherkin: guidance in `# lds: …` comments, `Feature: {{title}}`.
  10. User-track templates follow decision 11 and lds-old
      `migrate-to-two-track.md`: headings and guidance, and a `TODO:`
      stub where a fact is needed. `user-reference` ends with
      `**Full detail**:` and a guidance comment that asks for the link
      into the engineering reference.
  11. `root-readme`: the decision-11 sections (intro, Install, Quick
      Start, What you get, Documentation, Development, License), about
      80 lines when filled. Vars: `{{title}}` and `{{documentation}}`
      (one link line for each track that exists, built by the verb).
  12. `appendix`: `# {{title}}`, then `> **Parent**: [{{parent_title}}]({{parent}})`
      (decision 7), then guidance.
- **F. README index update.** For a page in a folder that has an index
  (a layer folder, or a user-track type folder):
  1. Read the folder README and its manifest entry.
  2. When the README is missing, or has no entry, or its sha256 is not
     the entry's `rendered`: keep it, and warn
     (`kept <readme>: it differs from its manifest entry; link <page> by hand`).
  3. Get the template bytes by the entry's `template` hash:
     `templates.ByHash`, or, for a `project` or `override` source, the
     current chain result when its hash still matches. When neither
     gives the bytes, keep the README and warn (`base unknown`).
  4. Rebuild the index var from the folder's pages, with the same code
     as `init` (`index` for a layer README, the type folder's var for the
     user README). Render with the recorded template, not the current
     one, so a template change never reaches a file through `new`
     (decision 2, "never replaces").
  5. Write the README with `ReplaceAtomic`, and update the entry's `vars`
     and `rendered`. Widen `ReplaceAtomic`'s doc comment: lds's state
     files, and rendered files that still match their manifest entry.
  - The index lists `.feature` files in the behaviors folder too (title
    from the `Feature:` line). `check` still scans `.md` only (backlog).
- **G. Manifest entry for a page.** `path`, `asset`, `source`,
  `template`, `vars` (`title`, `date`, and `number`, `parent`,
  `parent_title` or `documentation` where used), `rendered`. `new` never
  changes the entry of a page that exists.
- **H. Root.** `project.Open` (the walk-up, brief decision 2), as `check`
  does. No new C5.5 reader beyond the recorded disposition.

## Step 0: Contract check

In `nix develop`, run `toolsmith version` and `toolsmith check .` on
`main`. When the contract is still v1.8 and there is no finding, record
that in the PR and go on. When a new minor exists, stop and reconcile it
first, as the init plan's step 0 did, in its own commit.

## Step 1: Record the plan

- Copy this plan to `engineering/implementation/new-plan.md`, as is.
- In `backlog.md`, under "Port the page templates" and "`new` updates a
  README's index", add one line each that says this plan settles the open
  questions (link `new-plan.md`). The items leave the backlog in Finish.

Commit: `docs: record the new plan`.

## Step 2: Share the init code

Move code out of package `initverb`, with no change in behavior. init's
tests stay green unchanged.
- `.lds/manifest.yaml` code (`Manifest`, `Entry`, `ParseManifest`,
  `Encode`, `merge`, `HashPrefix`, the file and version constants,
  `validation.manifest`) → `internal/project` (`manifest.go`), with
  `LoadManifest(root *safefs.Root)` (read size-capped, parse).
- Page listing and titles (`pages`, `pageTitle`, `usableTitle`,
  `fileTitle`, `relDir`, `layerTitle`, `layerList`), `probe`,
  `unsafePath`, the writer and `renderReadme` → a new package
  `internal/scaffold`. Messages take the verb name, not a fixed
  "lds init".
- Keep `refusal.unsafe-path` and `validation.template` as the shared
  codes.

Commit: `refactor: share the manifest and scaffold code`.

## Step 3: Catalog: kinds and every template name

Extend `internal/templates/catalog.go`:
- Store each template's file name (`behavior-gherkin.feature`), so
  `Asset(name)` no longer adds `.md`.
- A kind table (item A): kind → layer or user folder, file extension,
  fixed template or "the layer's catalog", slug or number rule.
  Functions `Kinds()`, `Kind(name)`, `TemplatesFor(kind)`.
- Add the 8 non-layer templates to the catalog: `product-comparison`,
  `product-roadmap`, `user-getting-started`, `user-guide`,
  `user-explanation`, `user-reference`, `root-readme`, `appendix`. They
  are not selectable in the config.
- The pinned unported list grows to 22 names. Its comment keeps the link
  to `backlog.md`.

Commit: `feat(templates): add the kinds and every page-template name`.

## Step 4: Port the templates (three slices)

Each slice follows item E, adds each file's line to `history.lock`, and
removes its names from the pinned unported list. Each slice adds to one
table test: render every ported template with sample vars, run
`check.Run` on a tree that holds it and a README that links it, and
allow only `content.guidance`, `content.todo` and, for
`user-reference`, `user-reference.no-engineering-link` findings. The test also pins each template's
placeholder set (item E).
- **4a. Decisions and product:** `adr-madr-minimal`, `adr-y-statement`,
  `adr-madr-full`, `prd-lean`, `prd-epic-based`, `product-comparison`,
  `product-roadmap`. Commit: `feat(templates): port the decision and product templates`.
- **4b. Architecture, specs, reference, behaviors, implementation:**
  `architecture-c4-lite`, `architecture-arc42`, `spec-feature`,
  `spec-rfc`, `reference-cli`, `reference-config`,
  `reference-error-catalog`, `behavior-gherkin`,
  `implementation-tech-stack`. Commit: `feat(templates): port the layer templates`.
- **4c. User track, root README and appendix:** the six templates of
  items E10–E12. Commit: `feat(templates): add the user-track, root README and appendix templates`.

After 4c the pinned unported list is empty, and the test asserts that.

## Step 5: `lds new <kind> <title>`

- Top level, kind `plumbing`, ends in `surface.Annotate`. Root: item H.
- Flags: `--template`, `--slug`, `--date`. Plus `--json`, `-v`,
  `--project-root`.
- Steps: validate kind, title, slug and date; find the folder and file
  name (items A–C); resolve the template through `assetverb.Resolve`;
  check that its placeholders are exactly the vars the kind gives
  (`validation.template`); render; probe the path; `MkdirAll`;
  `CreateExclusive`; add the manifest entry (item G).
- Codes: `validation.kind`, `validation.title`, `validation.date`,
  `validation.selection`, `refusal.layer-skipped`,
  `refusal.no-user-track`, `refusal.page-exists` (the file exists),
  `refusal.unsafe-path`, `validation.template`, `validation.manifest`.
- Output: `created <path>` on stdout. `--json`: `{"schemaVersion":1,
  "root", "kind", "template", "source", "created":{"path","sha256"},
  "readme":{"path","status"}, "manifest":"created|updated"}`. When a
  write fails after the page exists, report the page, then the error.
- This step does not touch READMEs (`readme.status` is `none`).
- Tests: table tests for every kind and every code; e2e for each exit
  path; ADR numbering with gaps and a `0000`; a moved layer.

Commit: `feat(new): render a page from its layer's template`.

## Step 6: `new` updates the README index

Item F. `readme.status`: `updated`, `kept-modified`, `kept-unmanaged`,
`kept-base-unknown`, `missing`, or `none` (root README, appendix). A
warning goes to stderr in human mode. Exit 0 in every case.
Tests: an unmodified README is updated and `render(template, vars)`
rebuilds it; a hand-edited README is kept with a warning; a README from a
retired template version (history) is updated with that version; an
override README with a changed override is kept; a user-track page
updates the right var. After `init` then `new`, `lds init` still reports
"already current".

Commit: `feat(new): add each page to its folder's README index`.

## Step 7: `lds new appendix <page> <title>`

- `<page>`: a path, from the current folder, to an existing `.md` page
  in an engineering layer folder. Not a README, not an appendix, and not
  in the decisions layer (decision 7: ADRs never take appendices). A
  missing page is `not-found.page`; the others are
  `refusal.appendix-parent`.
- Writes `<layer>/appendices/<page-base>/<slug>.md` from the `appendix`
  template, with its manifest entry.
- Adds `- [<title>](appendices/<page-base>/<slug>.md)` to the parent:
  after the last list item of its `## Appendices` section, or after that
  heading when the section has no list; or, when there is no such
  section, a new `## Appendices` section at the end. Write with
  `ReplaceAtomic`. The parent's manifest entry does not change.
- `check` on the result: no `appendix.*` finding.

Commit: `feat(new): create an appendix and link it from its parent`.

## Step 8: Try it (not committed)

1. In a scratch copy of lds (`git archive HEAD`), run `lds new` once for
   every kind, then `lds check`. Expected: only `content.guidance` and
   `content.todo` errors and advisories, no `index.*` and no
   `appendix.*` finding. Then `lds init` reports "already current".
2. Edit one layer README by hand, then run `lds new`: the warning names it.
3. Report the results in the PR.

## Finish

1. In `backlog.md`: remove "Port the page templates" and "`new` updates a
   README's index and its manifest entry". Add the items deferred here:
   - the ADR change policy (lds-old `adr-policy.md`) goes into the
     skill's create guide;
   - `check` scans `.feature` files (index and content);
   - fixed lds-old page names (`vision.md`, `cli.md`, …) as skill
     guidance;
   - `new` does not update the parent page's manifest entry after it adds
     an appendix link.
   Commit: `docs: update the backlog after the new work`.
2. In `nix develop`, all must pass: `make check`, `make docs-check`,
   `toolsmith check .` (no findings), and
   `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...`.
3. Push `feat/new`, and open one PR into `main` with `gh pr create`. Its
   description gives: what each commit does; the output of the checks;
   the choices made without the user; the step 8 results; the
   follow-ups.
4. Do not merge it.

## Verification

- Unit and e2e tests for each step, run with `make check`.
- Every catalog template has a file, the unported list is empty, and
  every template renders and passes the item-E check test.
- In a scratch folder: `lds init`, then `lds new decision "Use SQLite"`
  gives `engineering/decisions/0001-use-sqlite.md`, a decisions README
  that links it, and a manifest entry with `number`, `title` and `date`;
  a second ADR gets `0002`; `lds new spec "X" --template spec-rfc` uses
  the RFC template; `lds new behavior "Y"` refuses when behaviors is
  `skip`; `lds new guide "Z"` updates the user README's guides index.
- On lds: `make docs-check` passes (no page is committed by `new`).
- `toolsmith check .` is clean. CI passes on the PR.
