# LDS next steps: the shape route — plan

## Context

PR #3 is merged: lds has `check`, `asset`, `init` and `new`, and every page
template is ported. The brief's order is `check`, `init`, `new`, then the
shape route. This plan builds the shape route: `lds shape scan`,
`validate`, `extract` and `close` (brief decisions 1, 4 and 5). It also
does the four backlog items that PR #3 added, and it adds the first two
skill guides (`guide/create.md`, `guide/shape.md`), because two of those
items are skill guidance.

Brief, decision 5: `scan` (CLI) writes `sources`; the skill drafts
`entries` and `excluded`; a human reviews the manifest as a git diff and
commits it. `validate` checks coverage, overlaps, duplicate targets and
hash freshness. `extract` copies ranges verbatim; its only transform is
`title`. Exact parity. No attribution comments. Reshape is a separate
skill pass. Extracted pages get no template-manifest entry. `close`
deletes the covered sources and `.lds/shape/`, and does not renumber.

The user settled these on 2026-12-10:
- **Links: verbatim.** `extract` does not rewrite links. `lds check`
  reports each broken link, and the skill fixes them in the reshape
  commit. `close` warns about pages that link to a deleted source. Link
  rewriting goes to the backlog.
- **Dogfood later.** This PR builds and tries the verbs on a scratch copy
  of the brief. A later session drafts the brief's real manifest, the
  user reviews it as a git diff, and it is committed in its own PR.
- **Parent entry after `new appendix`: no change.** A page entry records
  the render, not the current file. Every page differs from `rendered`
  when a writer fills its guidance, so the link line is one more edit.
  The future update verb merges against `render(template, vars)`. The
  backlog item closes with that note.
- **Blank lines are free.** A source line that holds only whitespace and
  is in no range is not a coverage gap.

## Rules for the work

Same as the earlier plans:
- Work on the branch `feat/shape`. Push it, and open one pull request
  into `main`. Do not merge it. Do not push `main`.
- Give each step to a subagent, and review its diff before the next one.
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

- **A. Command shape.** `lds shape` is a parent command with four leaves
  (`shape scan`, `shape validate`, `shape extract`, `shape close`), each
  `surface.Plumbing` and ended in `surface.Annotate`. The manifest walk
  (`internal/manifest/verbs.go` `collect`) and `verbPath` in
  `internal/cli/execute.go` already handle nested verbs. Root:
  `project.Open` (walk-up), as `new` does. Each leaf has `--json`, `-v`,
  `--project-root`; JSON output has `schemaVersion: 1`.
- **B. Shape manifest** `.lds/shape/manifest.yaml`, in a new package
  `internal/shape`:

  ```yaml
  version: 1
  sources:
    engineering/implementation/restart-brief.md: {sha256: "<hex>", lines: 520}
  entries:
    - id: restart-lds
      from:
        - {file: engineering/implementation/restart-brief.md, lines: 12-48}
      to: engineering/decisions/0002-shape-route.md
      title: The shape route      # optional
      confidence: high            # high | medium | low
      reason: chooses between alternatives
  excluded:
    - {file: engineering/implementation/restart-brief.md, lines: 400-430, reason: plan steps, done}
  ```

  - Parse with `yaml.Node`, with line numbers in errors and unknown keys
    rejected (`validation.shape-manifest`), the way `project` parses the
    config. Read size-capped (`scaffold.MaxStateBytes`).
  - `id`: the slug pattern `[a-z0-9]+(-[a-z0-9]+)*`, unique.
  - `lines`: `A-B` or `A`, 1-based, inclusive, `1 ≤ A ≤ B ≤ lines`.
  - `confidence` and `reason` are required on an entry; `reason` is
    required on an exclusion. `title` is one line, no control characters.
  - A line is the text up to and including `\n`; a last line with no
    `\n` counts. `\r` stays part of the line (bytes are never changed).
    `sha256` is over the raw file bytes.
- **C. `shape scan [<path>...] [--remove <path>]`.**
  - Each path is a file or a folder, from the current folder. A folder
    adds every `*.md` under it (recursive; hidden entries and symlinks
    skipped and reported). A named file may have any extension.
  - Refused (`refusal.shape-source`, names the file and the reason): a
    path outside the root, under `.lds/`, a symlink, not a regular file,
    over 1 MiB, invalid UTF-8 or a NUL byte.
  - With paths: add each source, or refresh its hash and line count. With
    none: refresh every recorded source. Each source reports `added`,
    `unchanged`, `changed` or `missing` (kept in the manifest; `validate`
    fails on it). `--remove` drops a source.
  - Creates `.lds/shape/manifest.yaml` (`version`, `sources`,
    `entries: []`, `excluded: []`) when it is missing.
  - Rewrites only the `sources` node and keeps `entries` and `excluded`
    as written (comments kept where yaml.v3 keeps them; layout may
    normalize). Writes with `ReplaceAtomic` (or `CreateExclusive`).
- **D. `shape validate`.** Prints findings as `check` does
  (`path:line: severity code: message`), then a coverage line for each
  source (placed, excluded, blank, total) and a state for each target.
  Error findings give exit 1 with `shape.findings-present`. Codes:
  - Sources: `shape.source-missing`, `shape.source-stale` (hash or line
    count differs: run `lds shape scan`), `shape.source-unknown` (a
    `from` or `excluded` file not in `sources`).
  - Ranges: `shape.range-invalid`, `shape.overlap` (any two ranges,
    placed or excluded, in one file), `shape.gap` (non-blank lines in no
    range, reported as `file:A-B`).
  - Entries: `shape.duplicate-id`, `shape.duplicate-target`.
  - Targets (`to`): `shape.target-invalid` (not `.md`, not in a track, a
    `README.md`, under `.lds/`, or a source path), `shape.target-skipped`
    (a skipped layer), `shape.adr-name` (in the decisions folder, not
    `NNNN-<slug>.md`), `shape.adr-number` (the number of an existing ADR
    or of another entry).
  - Title: `shape.setext-heading` (a titled entry with a setext heading
    in its ranges), `shape.heading-depth` (the shift would pass H6).
  - Target state (no finding): `pending` (absent), `extracted` (the file
    equals what `extract` would write), `changed` (it exists with other
    bytes; a finding only in `extract`).
- **E. `shape extract`.** Runs validate; on any error, prints the
  findings and writes nothing. It also refuses when a target is
  `changed` (`refusal.target-exists`). For each `pending` entry:
  - Join the `from` ranges in order with one blank line; give the last
    line a `\n` when it has none.
  - With `title`: write `# <title>` and a blank line first, and shift
    every ATX heading in the ranges (outside code; the source's own parse
    gives the flags) by `2 − shallowest`, so the shallowest becomes H2.
  - Parity: output lines = range lines + (number of ranges − 1) + (2 with
    a title). A mismatch is `internal.parity` before any write.
  - `MkdirAll`, `CreateExclusive`. `extracted` targets are left as
    `current`.
  - Update the README index of each target folder with
    `scaffold.UpdateIndex` (the `new` code: kept READMEs warn, exit 0),
    and write `.lds/manifest.yaml` once for the README entries.
    Extracted pages get no entry.
  - Output: one `created <path>` line per target; JSON lists targets with
    path, state, sha256 and lines, and the READMEs with status.
- **F. `shape close`.** Removes the shape workspace after the extract
  and reshape commits.
  - Refuses (`refusal.shape-open`) when validate gives any error other
    than target state, when a target is `pending`, or when a source is
    stale (a deleted source would lose its changes).
  - Deletes each source file, removes each deleted source's
    `.lds/manifest.yaml` entry, deletes `.lds/shape/manifest.yaml`, and
    removes `.lds/shape/` when it is then empty (else keeps it, with a
    warning).
  - Updates the README index of each folder that lost a page
    (`scaffold.UpdateIndex`).
  - Warns, for each page in the tracks that still links to a deleted
    source, `path:line`. `lds check` then reports them as `link.broken`.
  - Needs `safefs.Root.Remove(rel)` (a regular file only; refuses a
    symlink or a folder) and `RemoveEmptyDir(rel)`.
- **G. `check` changes.**
  - `.feature` files (backlog): in the behaviors layer folder, when the
    layer is not `skip`. Index rule: the folder README must link it
    (`index.page-unlinked`). Content rules: `# lds:` comment lines give
    `content.guidance`, `TODO:` gives `content.todo`, `{{name}}` gives
    `content.placeholder`. No link, heading or size rules.
  - `shape.open` (advisory): `.lds/shape/manifest.yaml` exists.
- **H. Skill guides.** New assets, resolved with `lds asset guide/<mode>.md`
  (the asset chain already serves any embedded path). Written in the STE
  light register and checked with `ste9 lint --mode register`.
  - `assets/guide/create.md`: lds-old `create.md`'s procedure (classify,
    check conflicts, run `lds new`, cross-link, update related docs); the
    ADR change policy from lds-old `templates/adr-policy.md` (status
    values; when to amend, supersede or extend); ADR numbers are never
    used again; the fixed page names (`vision.md`, `tech-stack.md`,
    `cli.md`, `comparison.md`) as the usual `--slug`.
  - `assets/guide/shape.md`: scan, draft entries and exclusions
    (classification by layer, confidence, reason, ADR numbers in `to`),
    validate until clean, the human review commit, extract and its
    commit, `lds check`, the reshape commit ("preserve, don't
    summarize"; fix broken links), close and its commit.
  - `assets/templates/skills/claude-code/judgment.md`: one router line
    that names both guides and the `lds asset` call.

## Step 0: Contract check

In `nix develop`, run `toolsmith version` and `toolsmith check .` on
`main`. When the contract is still v1.8 and there is no finding, record
that in the PR and go on. When a new minor exists, stop and reconcile it
first, in its own commit.

## Step 1: Record the plan

- Copy this plan to `engineering/implementation/shape-plan.md`, as is.
- In `backlog.md`, under each of the four PR #3 items, add one line that
  links `shape-plan.md`. The items leave the backlog in Finish.

Commit: `docs: record the shape plan`.

## Step 2: Shape manifest and file removal

- `internal/shape`: types, parse, encode of the `sources` node, range
  parsing, line splitting and blank-line test (items B and C). Table
  tests for every `validation.shape-manifest` case.
- `internal/safefs`: `Remove` and `RemoveEmptyDir` (item F), with unix
  tests for a symlink, a folder and a missing file.

Commit: `feat(shape): add the shape manifest and file removal`.

## Step 3: `lds shape scan`

Item C, plus the `shape` parent command in `internal/cli/root.go`.
Tests: unit tests for each source status and refusal; e2e for create,
refresh, `--remove` and an existing manifest whose `entries` survive.

Commit: `feat(shape): scan sources into the shape manifest`.

## Step 4: `lds shape validate`

Item D. Tests: one fixture for each finding code; blank lines free;
overlap between a placed and an excluded range; ADR number clash with an
existing ADR; each target state.

Commit: `feat(shape): validate the shape manifest`.

## Step 5: `lds shape extract`

Item E. Tests: one range; several ranges joined; a title with the shift
up and down; a last line with no `\n`; CRLF kept; a code fence with `#`
lines left alone; parity; a re-run is `current`; a `changed` target
refuses; a README index updated and a hand-edited README kept; no
`.lds/manifest.yaml` entry for the page.

Commit: `feat(shape): extract the manifest's ranges into pages`.

## Step 6: `lds shape close`

Item F. Tests: refusal for a pending target and a stale source; sources
and the workspace deleted; a source's own `.lds/manifest.yaml` entry
removed; a README index updated; an inbound link warned; an extra file in
`.lds/shape/` kept.

Commit: `feat(shape): close the shape workspace`.

## Step 7: `check` changes

Item G. Tests: a `.feature` page unlinked; `# lds:`, `TODO:` and
`{{name}}` in a `.feature` page; behaviors set to `skip` scans no
`.feature` file; `shape.open` advisory. After `lds init` and
`lds new behavior`, `check` reports the guidance in the `.feature` page.

Commit: `feat(check): scan feature files and report an open shape`.

## Step 8: Skill guides

Item H. A test asserts that `lds asset guide/create.md` and
`guide/shape.md` resolve, and that the projected `SKILL.md` names them.
Update any golden or doctor test that pins `SKILL.md`.

Commit: `feat(skill): add the create and shape guides`.

## Step 9: Try it (not committed)

1. In a scratch copy of lds (`git archive HEAD`), run `lds shape scan
   engineering/implementation/restart-brief.md`. Draft a small manifest
   by hand: two ADR entries (one with `title`), one page in another
   layer, and exclusions for the rest. Run `validate`, fix it until
   clean, then `extract`, `lds check`, `close`, and `lds check` again.
2. Negative runs: a source edited after `scan`; an overlap; a target
   that exists; `close` before `extract`.
3. Report the results in the PR: findings, created files, README status,
   and what `check` reports after `close` (expected: broken links from
   other pages to the brief).

## Finish

1. In `backlog.md`: remove the four PR #3 items ("The ADR change policy
   goes into the skill", "`check` scans `.feature` files", "Fixed page
   names as skill guidance", "The parent's manifest entry after
   `new appendix`"; the last one closes with the no-change note). Add:
   - `shape extract` rewrites relative links (the deferred option);
   - any item this work defers.
   Commit: `docs: update the backlog after the shape work`.
2. In `nix develop`, all must pass: `make check`, `make docs-check`,
   `toolsmith check .` (no findings), and
   `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...`.
3. Push `feat/shape`, and open one PR into `main` with `gh pr create`.
   Its description gives: what each commit does; the output of the
   checks; the choices made without the user; the step 9 results; the
   follow-ups (first: shape the restart brief with the user's review).
   Check the description with `ste9 lint --mode register`.
4. Do not merge it.

## Verification

- Unit and e2e tests for each step, run with `make check`.
- In a scratch folder: `lds init`; write `notes.md` with two sections;
  `lds shape scan notes.md`; add two entries (one ADR
  `engineering/decisions/0001-x.md` with a `title`); `lds shape validate`
  is clean; `lds shape extract` creates both pages, the decisions README
  links the ADR, and the ADR's line count equals the parity sum;
  `lds check` reports no `index.*` finding; `lds shape close` deletes
  `notes.md` and `.lds/shape/`; `lds init` still reports "already
  current".
- On lds: `make docs-check` passes; `lds asset guide/shape.md` prints the
  guide.
- `toolsmith check .` is clean. CI passes on the PR.
