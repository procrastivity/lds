# LDS restart brief

**Status:** written 2026-12-07. Refined 2026-12-07 to 2026-12-09: the ten
open questions, and two leftovers from "Fix from lds-old", are settled
under "Decided". This file lives in the new
repository, `procrastivity/lds` (`~/Code/lds`), and is not committed yet.
Decision 10 says what becomes of it.

## Decision so far

Start LDS again in a **new repository**. The old build is renamed to `procrastivity/lds-abandoned`
(checkout `~/Code/lds-abandoned`). Do not continue it, and do not queue the
15 issues in its `NEW-PLAN.md`. That plan is superseded. Its lessons are folded in below.

## Why restart

LDS is a documentation **methodology** first. The original project,
`~/Code/lds-old` (`simensen/lds-old`), is about 14k lines of agent
instructions and 16 templates. The old build, `procrastivity/lds-abandoned`, is
about 15k lines of Go. Almost none of the methodology reached it. Its source
map lists lds-old as "historical templates and workflows to evaluate, not
automatically import". From what we found, that evaluation never happened.
The effort went into safety ceremony: typed digests, consent prompts,
evidence records, a provider, and reconcile.

| lds-old has | Old build |
| --- | --- |
| Seven layers with purpose, stability, audience and an authority order (an ADR wins a conflict) | Layer names only, in its own docs |
| Template choice for each layer at install | 4 fixed adoption templates |
| Two install modes: fresh, and migration (shape existing docs) | Create-only, and it refuses legacy layouts |
| Migration as analyze → human review of a manifest → mechanical extraction, with hashes, "preserve, don't summarize", line-count parity and confidence routing | Nothing |
| `create.md`: classify, check conflicts, pick a template, number, cross-link | Nothing |
| Maintenance workflows: update, sync, refine, audit | A digest-gated update pipeline, with no drift or audit logic |
| Two-track migration: Diátaxis scaffold, reshape existing material, `TODO:` stubs, README signpost, accuracy pass | `docs/README.md` and one usage page |

A dogfood on xmr confirmed this (branch `docs/adopt-lds` in `~/Code/xmr`;
commits `ccf36b9`, `23ba7c3` and `a53ab36`). The useful output was four
boilerplate files and a link check. Every write needed the user's terminal.
Sorting xmr's existing docs, which is the job lds-old's migration mode was
for, was all hand work. Nothing said what an ADR should look like.

## What LDS is

LDS gives a project documentation in two tracks:
- `engineering/`: the design of record, in up to seven layers.
- `docs/`: user documentation in the four Diátaxis types.

LDS helps a project **get there** (start fresh, or shape existing docs into
the layers) and **stay there** (create pages correctly, maintain them, and
check them).

## Sources, in reading order

1. `~/Code/lds-old/content/simensen/layered-documentation-system/`
   (shortened to `old/` below):
   1. `old/LAYERED-DOCUMENTATION-SYSTEM.md`: the specification: layers, authority, classification, appendices and thresholds.
   2. `old/install.md`, steps 4–6: layer and template selection. Ignore its multi-session mechanics.
   3. `old/create.md`: the procedure for a new document.
   4. `old/analyze.md`, `old/review.md`, `old/extract.md` and `old/schemas/extraction-manifest.schema.yaml`: the shape route.
   5. `old/migrate-to-two-track.md`, phases 6–8: the user track, the README signpost and the accuracy pass.
   6. `old/maintenance/`: update, sync, refine and audit.
   7. `old/templates/`: the 16 templates.
2. Real adoptions, listed in `~/Code/lds-abandoned/engineering/architecture/source-repositories.md`:
   xcind, scind, hypomnema and bizapps-symfony-bot. Surveyed on 2026-12-07
   (hypomnema is not on this machine). See "Adoption evidence" below.
3. `~/Code/xmr`, branch `docs/adopt-lds`: the first test case. Its
   `engineering/migration/decisions.md` (D1–D26, one log file) is a real job
   for the shape route. About 10 entries are real ADRs; the rest are specs,
   reference tables, rollout plans and audits.
4. The old build (`~/Code/lds-abandoned`): only for the lessons and the reference code named below.

## Keep from lds-old

- The seven layers, the authority order (revised by decision 8), and "one
  canonical place for each fact".
- Template choice for each layer (MADR minimal, Y-statement or MADR full for
  ADRs, and so on), recorded so that later commands use it.
- Both entry routes, as first-class routes: **fresh** (scaffold, then write)
  and **shape** (classify existing docs into the layers).
- The shape route's core: an agent drafts a classification manifest, a
  human reviews it, and the extraction is mechanical. Content is preserved,
  not summarized. Hashes detect source changes. Line-count parity shows lost
  content.
- `create.md`'s procedure: classify, check conflicts, choose the template,
  choose the location and number, cross-link, update related docs.
- The two-track rules: "reshape, don't summarize", `TODO:` stubs instead of
  invented facts, the README as a signpost, and an accuracy pass against real
  behavior.

## Fix from lds-old

- **Too much prose.** The model did mechanical work. For example,
  `install.md` is 2780 lines, and it needs a `/clear` between sessions. Move
  the mechanics into the CLI, and keep the agent instructions short.
- **The user track has no templates.** The Diátaxis guidance exists only
  inside the migration workflow. Fixed by decision 11.
- **Naming drift.** Layer 2 is "Vision", but its folder is `product/`.
  Behaviors live in `features/`. The user-track folders are
  `getting-started/` and `guides/`, not tutorials and how-to. Fixed by
  decision 3.
- **Maintenance workflows are copied into each project.** The copies
  drift from the distribution. Fixed by decision 6.
- **The extraction manifest schema is 1112 lines.** Fixed by decision 5.
- **Tooling tiers** (Vale, Log4brains, Structurizr). Dropped by decision 12.

## Keep from the old build (lessons, not code)

- No model provider in the CLI. The harness model does all judgment work.
- No reconcile.
- **Git is the review boundary.** No digests, no typed confirmations, and no
  terminal requirement. Agents and CI can run every command.
- Writes create files. Mechanical edits, such as adding an index link, are
  allowed. lds never replaces a page's content, with one exception: the
  explicit template-update verb (see Decided, item 2).
- Generated text is plain Markdown: no punctuation escaping, and no line
  citations in reader-facing pages.
- `check` reports unfilled guidance, `TODO:` stubs and placeholder text.
- Every refusal names the file and the reason. "Already current" is a success.
- macOS and Linux from the first release. Release binaries, an install
  method, and a CI recipe that works outside GitHub Actions.
- Help text says what a command does, not what it refuses to do.
- **Reference code:** the link and heading-anchor checker behind
  `lds review`. Port its logic, and leave the rest.
- **Toolsmith:** generate the new repository with `toolsmith new`, and do
  not copy the current chassis. `toolsmith check` on the old build reports
  one finding: its contract reconciliation is at v1.2, and the contract is at
  v1.6. xmr's `engineering/migration/toolsmith-feedback.md` says that a
  fresh skeleton is already stale at birth, so reconcile on day one.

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

## Adoption evidence

Surveyed on 2026-12-07: xcind, scind and bizapps-symfony-bot (`~/Code`), and
xmr on `docs/adopt-lds`. hypomnema is not on this machine.

- **Routes.** scind and bizapps were shaped from existing docs. xcind was
  generated fresh from scind's canon and code. xmr got a fresh skeleton next
  to its existing docs, and nothing was sorted.
- **Shape needs a close-out.** bizapps (`43c70bc`) renumbered its ADRs,
  normalized them to the template, set them to accepted, stripped the
  "Migrated from" comments from 71 docs, and deleted the migration scaffolding.
- **Folders.** All three use `product/` for Vision and
  `engineering/behaviors/` for Behaviors. scind moved a root `features/` into
  the tree. xcind's user track is `getting-started/`, `guides/`,
  `reference/` and `explanation/` (xcind ADR-0014).
- **Confidence folders.** No `blackhole/` was ever committed. `.migration/`
  was deleted after each shape. scind's guide still describes both folders.
  xmr's own `engineering/migration/` (a port record) clashes with the name.
- **Maintenance copies drift.** All three carry `maintenance/{audit,refine,sync,update}.md`.
  `refine.md` is 189, 507 and 533 lines in xcind, scind and bizapps.
- **Appendices.** All three use `<layer>/appendices/<doc>/`.
- **Behaviors is the weakest layer.** 12, 2 and 0 feature files.
- **Harnesses.** xcind and bizapps use Claude Code only. xmr supports
  Claude Code, Pi and OpenCode.
- **xmr's log** amends entries in place (D16 amends D12; D26 replaces part
  of D23), and parallel branches collide on sequential IDs (D25, D26).

## Decided

1. **Default route: shape, with a shared `init`.** `init` always records the
   selections and scaffolds the tracks. The routes differ only in what comes
   next: fresh writes pages; shape classifies the existing docs into a
   manifest and extracts them. When the skill finds Markdown outside the
   tracks, it proposes the shape route, and the user can decline. The shape
   route ends with a close-out step (see the bizapps evidence).
2. **Selections and templates: embedded templates, a checked-in project
   folder, and a manifest that keeps three-way updates possible.**
   - **Embedded and resolved just-in-time.** Templates ship in the binary.
     `lds new` and an `asset <path>` verb (modelled on
     `xmr plumbing asset <path>`) resolve each template at the time of use:
     project (`.lds/assets/templates/…`), then user
     (`$XDG_CONFIG_HOME/lds/templates/…`), then share, then embedded. This
     is the toolsmith C5.1 and C5.5 chain.
   - **Project folder `.lds/`, checked in.** It holds the config (the track
     roots, and each layer's template or `skip`), the project overrides
     under `assets/`, and the project manifest. The user level has its own
     manifest.
   - **Project root: walk up to the nearest `.lds/`.** `--project-root`
     overrides it. This deviates from toolsmith C5.5, which says a tool
     "MUST NOT infer a root from cwd, Git metadata, or environment". Record
     the deviation in an lds ADR, and file the follow-up in
     "What happens to the old pieces".
   - **Export.** An export verb (name not chosen) writes a default template
     to the project or user level as raw bytes. Export never substitutes
     placeholders, so the recorded hash is the template's own hash.
   - **Manifest entries.** Each file that lds exports or renders gets an
     entry. Rendered files are the scaffold files from `init` and **every
     page from `lds new`**:

     ```yaml
     path: engineering/decisions/0007-use-sqlite.md
     asset: templates/adr-madr-minimal.md
     template: sha256:…   # the raw template, found in the embedded history
     vars: {number: "0007", title: "Use SQLite", date: "2026-12-07"}
     rendered: sha256:…   # quick test for "unmodified"
     ```

     For exports, `vars` is empty and `rendered` equals `template`.
   - **Exact merge base, with no copies.** The binary embeds every released
     version of each template, addressed by sha256. The base of a file is
     `render(template_by_hash, vars)`. The new version is
     `render(new_template, vars)`. Rendering must be plain, deterministic
     `{{name}}` substitution, with no functions, clock or environment. A
     date is a recorded variable.
   - **Updates.** When a file still matches its `rendered` hash, it is
     unmodified, and an update overwrites it and updates the manifest. When
     it differs, lds reports it as modified with a diff, and refuses
     without `--force`.
   - **Three-way merge: a stretch goal, never blocked.** Embedded history
     plus recorded vars give base, ours and theirs. Do not ship any design
     that loses one of the three.
   - **Pages and the "never replaces" rule.** A template change reaches an
     existing page only through the explicit update verb, run on named
     pages. That verb refuses on conflict. No other command touches page
     content.
   - **Manifest upkeep.** A page that is moved or deleted leaves a stale
     entry. `check` reports it, and a mechanical fix-up updates it.

3. **Naming: the layer name is the folder name, and the names match the
   adoptions.** xcind, scind and bizapps need no renames.

   | Layer | Folder |
   | --- | --- |
   | 1. Decisions | `engineering/decisions/` |
   | 2. Product | `engineering/product/` (main page `vision.md`, also `glossary.md`, `comparison.md`, `roadmap.md`) |
   | 3. Architecture | `engineering/architecture/` |
   | 4. Specifications | `engineering/specs/` |
   | 5. Reference | `engineering/reference/` |
   | 6. Behaviors | `engineering/behaviors/` (a project can move it in `.lds/config.yaml`, for example to a root `features/` for a test runner) |
   | 7. Implementation | `engineering/implementation/` |

   "Vision" is no longer a layer name. It names the Product layer's main page.
   The user track is the one exception to the rule, because its folders are
   named for readers: `getting-started/` (Diátaxis tutorials), `guides/`
   (how-to), `reference/` and `explanation/`. The track README gives the
   Diátaxis term once. Everywhere else, LDS uses the folder name.

4. **Confidence folders: none. Confidence is a manifest field only.**
   - No `migration/` or `blackhole/` folder is ever written.
   - Each manifest entry carries `confidence` (high, medium or low) and
     `reason`. Both are review aids, and they do not route content.
   - The CLI computes coverage per source file, flags overlaps, and lists
     every line that no entry covers.
   - `extract` refuses until every line of every source has a target or an
     `excluded` entry with a reason. The skill and the human resolve the
     gaps first.
   - The shape workspace is `.lds/shape/`. It is not named `migration/`,
     which avoids the clash with xmr's own `engineering/migration/`.
   - The old "suggest heuristic updates" output is dropped. The
     classification guidance lives in the projected skill.

5. **Shape manifest: YAML, five entry fields, and git as the approval.**
   It lives at `.lds/shape/manifest.yaml`.

   ```yaml
   version: 1
   sources:                        # written by `lds shape scan`, never by the model
     engineering/migration/decisions.md: {sha256: "…", lines: 812}
   entries:
     - id: d01-one-binary
       from:                       # ordered; one item is the normal case
         - {file: engineering/migration/decisions.md, lines: 12-48}
       to: engineering/decisions/0001-one-binary-carries-all-skills.md
       title: One binary carries all the skills   # optional
       confidence: high            # review aid only (decision 4)
       reason: chooses between alternatives; expensive to reverse
   excluded:
     - {file: engineering/migration/decisions.md, lines: 400-430, reason: C3 audit record, not a decision}
   ```

   - **The division of work:**
     - `scan` (CLI) writes `sources`.
     - The skill drafts `entries` and `excluded`.
     - A human reviews the manifest as a git diff and commits it. The
       commit is the approval, so there are no status, review-log or
       approval fields.
   - **`validate`** checks four things:
     - Coverage: placed lines plus excluded lines equal every line.
     - No overlaps.
     - No duplicate `to`. To merge several sources into one page, use
       several `from` items.
     - Hash freshness: a changed source needs a new `scan`.
   - **`extract`** copies the ranges verbatim. It joins several `from`
     items with one blank line. Its only transform: `title` adds an H1 and
     shifts the headings so the shallowest becomes H2. It refuses to
     overwrite an existing file.
   - **Exact parity.** For each target, the output lines must equal the
     range lines, plus the separators, plus the title lines. This replaces
     the old ±10% variance.
   - **No attribution comments** in pages. The manifest and the commit
     message record the origin.
   - **Reshape is a separate step.** Normalizing a page to its layer's
     template is a skill pass after extraction, under "preserve, don't
     summarize". It goes in its own commit, so the diff shows exactly what
     changed. lds-old's `transform`, `summarize`, `field_mappings`,
     per-layer manifest copies, summaries and warnings are dropped.
   - **Extracted pages get no template-manifest entry** (decision 2),
     because no template rendered them.
   - **Close-out (`lds shape close`)** deletes the fully covered sources
     and `.lds/shape/`. Git keeps the history. ADR numbers are chosen in
     the manifest's `to` paths, so the close-out does not renumber.

6. **Maintenance: mechanics go to the CLI, and judgment goes to one projected
   skill with guides loaded at the time of use. No copies in projects.**

   | lds-old workflow | New home |
   | --- | --- |
   | `audit.md`, `audit/audit-ongoing.md`, `audit/common-audit.md` | `lds check`. `audit-ongoing.md` is in effect its specification. |
   | `audit/audit-migration.md` | `lds shape validate` and the parity check (decision 5) |
   | `update.md` and `sync.md` | One skill mode, **drift**. Its trigger is a known change or a sweep. It finds the authoritative doc, edits it, then cascades. |
   | `refine.md` | Skill mode **refine** (placement, duplication, ADR coverage, clarity). Thresholds and required headings go to `check`. |
   | `create.md` | Skill mode **create**: classify, check conflicts, run `lds new`, cross-link, update related docs |
   | `migrate-to-two-track.md` phases 6–8 | Skill mode **accuracy**: re-read user pages against real behavior |

   The skill also has the **setup** mode (the `init` interview) and the
   **shape** mode (draft the manifest, then reshape).
   - `lds install <harness>` projects **one `lds` skill**. It has a short
     router and loads each mode's guide on demand with
     `lds asset guide/<mode>.md`.
   - That call resolves project, then user, then embedded (decision 2). A
     project overrides a guide with `.lds/assets/guide/<mode>.md`, and the
     export manifest tracks the file. A project cannot change the projected
     skill itself, because toolsmith C5.5 says project assets "MUST NOT
     affect … install".
   - `check` reports existing `engineering/maintenance/{audit,refine,sync,update}.md`
     copies as replaced by the skill. A human removes them. Project-specific
     files, such as xcind's `releasing.md`, stay.

7. **Appendices: keep them as a convention that the CLI supports, with
   advisory thresholds.**
   - **Layout:** unchanged, `<layer>/appendices/<page-basename>/<name>.md`.
     ADRs never take appendices.
   - **`lds new appendix <page> <title>`** creates the file with one parent
     line (`> **Parent**: [Page](../../page.md)`) and adds a link to it in
     the parent page. The old duplicate footer goes.
   - **`check`, structure:** an appendix needs an existing parent, and the
     parent must link to it. An unlinked appendix is an orphan.
   - **`check`, advisory:** it reports a code block of 50 lines or more, a
     table of 20 rows or more, or a list of 10 items or more in a main page
     as "consider an appendix". These findings never fail the run. The three
     numbers are in `.lds/config.yaml`.
   - The "always appendix" pattern rules (complete files, error catalogs,
     shell scripts) become guidance in the refine mode, not CLI rules.

8. **Authority order: all seven layers, Behaviors conditional, and the user
   track last.** When two documents conflict, the higher one wins, and the
   lower one is updated.
   1. Decisions (accepted ADRs). A change needs a superseding ADR.
   2. Behaviors, only when they run in CI and pass. When they do not run,
      they rank with Specifications.
   3. Product
   4. Architecture
   5. Specifications
   6. Reference
   7. Implementation
   8. The user track (`docs/`), below all of engineering. It is a derived
      view, so a conflict means the user page is wrong.

   This fixes lds-old, which left out Architecture and put Behaviors 2nd in
   one file and 6th in another. The skill applies the order. The CLI does
   not need it. The layer numbers in decision 3 are display order only.

9. **Harnesses: Claude Code first. Pi and OpenCode follow early.**
   - The first release projects the skill into Claude Code only, the one
     harness in the toolsmith skeleton.
   - Port the `pi` and `opencode` packages from `xmr/internal/harness/` as
     an early follow-up, after `init`, `check` and `new` work and the
     skill's router has settled. Each port is a registry row plus a
     projection package (toolsmith C4.2).
   - From day one, the skill text names no harness-specific feature. It uses
     only `lds …` commands and guides loaded with `lds asset`, so the ports
     need no skill rewrite.

10. **Home and dogfood: `procrastivity/lds`, documented with LDS from its
    first documents commit.**
    - The repository is `procrastivity/lds` on GitHub, public, cloned to
      `~/Code/lds`. The old build is `procrastivity/lds-abandoned`.
    - The first documents commit is written by hand to the decided layout:
      `.lds/config.yaml`, `engineering/decisions/0001-restart-lds.md` (the
      restart and the split between skill and CLI), and
      `engineering/product/vision.md` (from "What LDS is" and "Why
      restart"). It also commits this brief, as is, as
      `engineering/implementation/restart-brief.md`. Layer 7 is the
      short-lived layer.
    - When `check` exists, it runs in CI on lds's own docs.
    - When `init` exists, `lds init` on this repository must report
      "already current".
    - **The shape route's first fixture is this brief.** It mixes about ten
      ADR-shaped decisions with evidence and plans, the same kind of job as
      xmr's log. Shaping it produces ADRs 0002 onward and retires the
      brief. xmr is the second fixture.
11. **User-track templates: one template for each type, plus a README
    signpost.** They come from the rules in `migrate-to-two-track.md`.
    - `getting-started`, `guide` and `explanation`: headings and guidance.
      A missing fact is a `TODO:` stub, never an invented fact.
    - `reference`: a short narrative summary with no full flag or variable
      tables. It ends with `**Full detail**: [engineering/reference/<file>](…)`.
      The engineering reference stays the single source of truth.
    - `readme`: the root README signpost, with sections in this order:
      intro, Install, Quick Start, What you get, Documentation (links to
      both tracks), Development, License. The target is about 80 lines.
    - Each type has one template, with no alternatives, so `init` asks only
      whether to include the user track. `lds new guide "…"` and the others
      work like the engineering kinds.
    - `check` gives an advisory finding when a user reference page has no
      link into the engineering reference.
12. **Tooling tiers: dropped.** There is no tier question at `init`, and
    nothing is recorded. The two template options that never had a file,
    Structurizr DSL (architecture) and Doctest-style (behaviors), are also
    dropped. The setup guide keeps one short paragraph that lists optional
    tools: markdownlint, Vale and a Gherkin runner. `lds check` replaces the
    old Tier 3 link checker.

## What happens to the old pieces

- toolsmith: add `~/Code/toolsmith/feedback/lds.md`, item 1: "Allow a
  marker-file project root. A tool MAY take the root from the nearest
  ancestor that contains `.<tool>/`, and `--project-root` overrides it."
  This relaxes C5.5, so it needs a toolsmith DECISIONS.md entry first.
  Write the file when the lds repository exists.
- `procrastivity/lds-abandoned`: freeze it. Archive it when the new tool can do `init` and `check`.
- `NEW-PLAN.md`: superseded. Do not queue its issues.
- The wip Linear config in `~/Code/lds-abandoned` (team BDS, project lds): it is
  configured, and nothing is queued. Point it at the new repository, or
  remove it.
- wip backlog entry `01M98K3WKENHTH2CTVHDFN5B94` (the update veto message):
  decline it as superseded.
- xmr branch `docs/adopt-lds`: keep it as a test case. Its generated pages
  still have escaped punctuation. Fix them by hand, or redo them with the
  new tool.

## Suggested first steps in the new repository

1. Initialize the repository with toolsmith. See "Initialize with toolsmith" below.
2. Write the first documents commit by hand, as decision 10 describes:
   `.lds/config.yaml`, ADR-0001, `product/vision.md`, and this brief as
   `engineering/implementation/restart-brief.md`.
3. Build `check` first, because it is the smallest command and it reuses the
   link checker. Then build `init` with selections, then `new` with the
   template manifest, then the shape route.
4. Test each step on lds's own docs, then on xmr. The shape route's first
   job is this brief.

## Initialize with toolsmith

> **When the brief is agreed:** now would be a good time to start a session
> in planning mode. Use this prompt:
>
> ```
> Read RESTART-BRIEF.md. Plan "Initialize with toolsmith" and the first command,
> `check`, as the brief describes. Get my approval before you change any files.
> ```

These steps were tested on 2026-12-07 on a scratch copy of the empty clone,
with toolsmith `v0.0.3-7-gb109078` (built 2026-11-12).

1. Check the toolsmith version with `toolsmith version`. When a newer release
   exists, install it first, because the skeleton comes from the binary.
2. In `~/Code/lds` (the empty clone), run:

   ```sh
   cd ~/Code/lds
   toolsmith new
   ```

   With no name, `toolsmith new` works in place. It takes the tool name from
   the folder (`lds`) and the module path `github.com/procrastivity/lds`.
   It keeps `RESTART-BRIEF.md`, and it keeps any existing `README.md`,
   `.gitignore` and `LICENSE`. In place, it does not commit: the scratch test
   left 18 new untracked entries.
3. Follow the checklist that `toolsmith new` prints:
   1. Fill every `TODO(lds)` marker (`grep -rn 'TODO(lds)'`): the root `Short`,
      the README, the flake `meta.description`, the judgment and
      agent-guidance assets, and the skill description.
   2. `CGO_ENABLED=0 go build ./... && go test ./...` (this passed in the skeleton).
   3. `go mod vendor`. Commit `vendor/` whenever a dependency changes.
   4. `make hooks` installs both pre-commit stages.
   5. Decide the verb surface (see "Proposed architecture"). Register each verb
      in `internal/cli/root.go`, one package each, and end every constructor
      in `surface.Annotate`.
   6. **Skip the migration step.** This is a fresh tool, not a port of the
      old build. Read `toolsmith doc playbook/bootstrap.md` instead of
      `playbook/migrate.md`.
   7. Run `toolsmith check .` and clear the findings. **Expect one at once:**
      `C3.10: manifest --json reconciliation is stale at v1.2; current minor is
      v1.6`. A fresh skeleton is stale at birth. Clear it with
      `toolsmith doc playbook/reconcile.md`.
   8. Add the tool to toolsmith's `TOOLS.md`.
4. Commit the skeleton as the first commit, and keep the brief out of it.
   Commit the brief, or the documents that come from it, separately.
5. When you want wip tracking, run `wip init` in `~/Code/lds`. wip's Linear
   config is still on the old clone (`~/Code/lds-abandoned`). Configure it
   again here, with `wip plumbing outbox backend|target|project`.
