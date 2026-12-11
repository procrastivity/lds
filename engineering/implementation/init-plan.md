# LDS next steps: templates, `asset` and `init` — plan

## Context

PR #1 is merged: lds has the toolsmith chassis, its first documents, and
`lds check`. The brief's order is `check`, then `init`, then `new`, then
the shape route. `init` needs two things that do not exist yet: templates
to render, and the asset chain to resolve them. This plan builds those, then
`init`, and runs `init` on lds itself (decision 10).

Two facts changed since PR #1:
- **toolsmith is v0.0.8, with contract v1.8.** `toolsmith check .` on
  `main` now reports `C3.10: … stale at v1.7; current minor is v1.8`. The
  v1.8 row is C1.1, C6.2, C6.4, C6.5 (T42): GitLab as a second forge, and
  an anchored `tag_pattern` when `bin-v*` tags exist. lds's `cliff.toml`
  already has `^v[0-9]+\.[0-9]+\.[0-9]+$`, and lds has no tags.
- **The reconcile record says** that the next reconciliation must review
  C5.5 against the walk-up code (`internal/project/root.go`).

The user settled these on 2026-12-10:
- **"Already current"**: `init` creates only missing files and never
  changes an existing file. The `init` slice runs `lds init` on lds once
  and commits what it creates. After that, `lds init` on lds reports
  "already current", and CI checks it.
- **Selections**: flags, with defaults (below). When `.lds/config.yaml`
  exists, `init` reads it; a flag that disagrees is a refusal.
- **Templates**: this plan writes the README templates and a catalog of
  the selectable names. The page templates and the user-track templates
  ship with the `new` plan. A backlog page and a code-level list keep the
  port from getting lost.

## Rules for the work

Same as the first-steps plan:
- Work on the branch `feat/init`. Push it, and open one pull request into
  `main`. Do not merge it. Do not push `main`.
- Give each slice to a subagent, and review its diff before the next one.
- Run Go, `make` and `toolsmith check` in `nix develop`. Commit inside
  `nix develop --command`, so the hooks have their tools.
- When a choice comes up that this plan does not settle: keep the brief's
  decisions, record the choice in the PR under "Choices made without the
  user", and continue.
- The brief and the first-steps plan stay as is.
- Ask the user before any action outside this repository (toolsmith, a test
  project, GitHub settings). When the user is not available, list it as a PR
  follow-up.

## Settled for this plan

- **G. Asset names.** Templates live under `assets/templates/`, as
  decision 2's manifest example shows (`asset: templates/adr-madr-minimal.md`).
  README templates are `templates/readme-engineering.md`,
  `templates/readme-user.md`, and `templates/readme-<layer>.md` for the
  seven layers. `templates/skills/` stays reserved for the harness
  projection. Guides (`guide/<mode>.md`) come with the skill, not here.
- **H. Template history.** Decision 2 needs every released template
  version, by sha256, so a merge base can be rebuilt. Retired versions go
  in their own embed package, `internal/templates/history/<sha256>`, not
  under `assets/`, so they are not assets and cannot be overridden (C5.4
  allows a separate embed package). A lock file
  `internal/templates/history.lock` lists `path sha256` for every version
  ever shipped. A test fails when a current template's hash is not in the
  lock, or when a locked hash is neither a current template nor a history
  file. Changing a template therefore forces you to keep its old bytes.
- **I. Rendering.** `{{name}}` substitution only, with no functions, clock
  or environment (decision 2). A placeholder with no value is an error. A
  value is inserted as is, with no escaping. README templates carry no
  `<!-- lds: … -->` guidance, because `check` reports it as an error.
- **J. README index.** A scaffolded README lists the pages that already
  exist in its folder, in the variable `{{index}}`: one
  `- [<H1 text, or the file name>](<file>)` line for each page, sorted by
  file name, or the line `No pages yet.` The engineering README gets
  `{{layers}}` (a link to each used layer folder, in display order). The
  user README gets one index variable for each of the four type folders.
  Because the index is a recorded variable, `render(template, vars)`
  rebuilds the file exactly.
- **K. Defaults.** A layer with no `--layer` flag gets the recommended
  template from lds-old `install.md` step 4. Two layers have no
  recommendation there: Reference defaults to `reference-cli` (lds's own
  choice), and Behaviors defaults to `skip` (the adoption evidence: the
  weakest layer). The user track is included by default, at `docs`.
  Thresholds are written at 50, 20 and 10.
- **L. Root for `init`.** `--project-root` when given, otherwise the
  current folder. `init` does not walk up, because it creates the marker.
  When the current folder has no `.lds/` but an ancestor has one, `init`
  refuses and names that root, so that `init` in a subfolder never starts
  a nested project by accident.
- **M. Root for `asset`.** The same walk-up as `check` (brief decision 2),
  but a missing project is not a refusal: `asset` then resolves without
  the project layer. Step 0 records this second walk-up reader under C5.5.

## Step 0: Reconcile with contract v1.8

Follow `toolsmith doc playbook/reconcile.md`, as in the first-steps step
2b.
1. Review C1.1, C6.2, C6.4 and C6.5 (T42). Expected: holds or not
   applicable, because lds is on GitHub, its `tag_pattern` is anchored,
   and it has no `bin-v*` tags. Verify, do not assume.
2. Review C5.5 against `internal/project/root.go` and `check`, as the
   record asks. Disposition stays "owner decision, brief decision 2".
   Say that `asset` (step 4) and `init` (step 5) will add readers, and
   that their walk-up rules are items L and M.
3. Add a v1.8 section to `engineering/implementation/toolsmith-reconcile.md`,
   and write `evidence/2026-12-10-contract-v1.8.md`.
4. When nothing diverges, set `contractReconciledMinor` to 8, update the
   pinning e2e test, and run `toolsmith check .`: it must be clean.

Commit: `chore: reconcile with toolsmith contract v1.8`.

## Step 1: Record the plan and the template backlog

- Copy this plan to `engineering/implementation/init-plan.md`, as is.
- Write `engineering/implementation/backlog.md`. Its first item, "Port the
  page templates", must stand alone:
  - the source: the 16 page templates in lds-old `templates/` (list them,
    and note that `adr-policy.md` is a policy page, not a template);
  - the target: `{{name}}` placeholders and `<!-- lds: … -->` guidance
    (plan item C of the first-steps plan), and plain Markdown;
  - the user-track templates from decision 11 (`getting-started`,
    `guide`, `reference`, `explanation`) and the root README signpost;
  - the open questions: lds-old allowed "Both" for Specs and a
    combination for Reference, but the config holds one template for each
    layer; the product extras (`comparison`, `roadmap`) are extra page
    kinds, not selections;
  - done when: every catalog entry has a template file, and the list of
    unported names in the catalog (step 3) is empty.
- Add other deferred items from this plan as backlog items: user and
  project overrides as merge bases (step 5), and the `new` index update.

Commit: `docs: record the init plan and the template backlog`.

## Step 2: Shared no-follow file access

Move the reader in `internal/verbs/check/tree*.go` to a new package
`internal/safefs`, and add the write side. `check` keeps its behavior and
its tests.
- Read side: `Stat`, `ReadFile` (regular files, size-capped), `ReadDir`,
  as now (`openat` with `O_NOFOLLOW`, one component at a time).
- Write side, on unix:
  - `MkdirAll(rel)`: `Mkdirat` for each missing component, then reopen
    with `O_NOFOLLOW|O_DIRECTORY`; an `EEXIST` race reopens.
  - `CreateExclusive(rel, data)`: `Openat` with
    `O_WRONLY|O_CREAT|O_EXCL|O_NOFOLLOW|O_CLOEXEC`, mode 0644, a full
    write, `Sync`, `Close`. `EEXIST` is returned as is, for the caller.
  - `ReplaceAtomic(rel, data)`: a scratch file in the same folder, `Sync`,
    `Renameat`, then `Sync` the folder. Only for lds's own state files
    under `.lds/`, never for pages.
- Other systems: a best-effort `Lstat` walk, as `tree_other.go` does now.
- Port the logic of lds-abandoned `internal/adoption/create_linux.go`, not
  its plan-then-apply identity checks: `init` works in one pass.

Commit: `refactor: share no-follow file access in internal/safefs`.

## Step 3: Templates: catalog, README templates and history

New package `internal/templates`:
- **Catalog**: for each layer, the selectable names, the default (item
  K), and whether each one is ported. Names from lds-old:
  - decisions: `adr-madr-minimal` (default), `adr-y-statement`,
    `adr-madr-full`;
  - product: `prd-lean` (default), `prd-epic-based`;
  - architecture: `architecture-c4-lite` (default), `architecture-arc42`;
  - specs: `spec-feature` (default), `spec-rfc`;
  - reference: `reference-cli` (default), `reference-config`,
    `reference-error-catalog`;
  - behaviors: `behavior-gherkin` (the default is `skip`);
  - implementation: `implementation-tech-stack` (default).

  Every page template is unported in this plan. A test pins the unported
  list, with a comment that links `engineering/implementation/backlog.md`.
- **README templates**: `assets/templates/readme-engineering.md`,
  `readme-user.md`, and `readme-<layer>.md` for the seven layers. Each
  one: an H1, a short paragraph on what belongs in the folder (from lds-old
  `LAYERED-DOCUMENTATION-SYSTEM.md` and decisions 3 and 8), then the index
  variable. The engineering README gives the authority order (decision 8).
  The user README gives the Diátaxis term for each folder once
  (decision 3) and links to `../engineering/`. Write them in the STE light
  register; check them with `ste9 lint --mode register`.
- **Render**: `Render(template []byte, vars map[string]string) ([]byte, error)`,
  item I.
- **History**: item H. Seed `history.lock` with the README templates.
  History files stay empty until a template changes.
- **Config validation**: `internal/project` checks each layer's template
  name against the catalog. An unknown name is `validation.config`.
  This replaces the kebab-case-only check.

Commit: `feat(templates): add the catalog, the README templates and their history`.

## Step 4: `lds asset <path>`

- Top level, kind `plumbing`, ends in `surface.Annotate`.
- Root: item M. Resolve with `asset.ResolveIn(root, name)`, also when
  there is no root (`ResolveIn("", name)`), so the known-name check always
  applies. Do not copy the test project's plain `Resolve` path.
- Human output: the bytes on stdout, unchanged. One line on stderr:
  `asset: <name>: <source> <file>` (the file is empty for `embedded`). So
  an agent sees the source, and stdout stays pipe-safe.
- `--json`: `{"schemaVersion":1, "path", "source", "file", "sha256",
  "content"}`.
- Codes, added when they first appear: `not-found.asset` (unknown name,
  `fs.ErrNotExist`); `refusal.unsafe-asset` (an invalid name, a symlink, a
  non-regular file, or a permission error: C5.5 says these refuse). The test
  project flattens all of them to `not-found.asset`; lds does not.

Commit: `feat(asset): print an asset with its source`.

## Step 5: `lds init`

- Top level, kind `plumbing`. Flags: `--layer <layer>=<template>|skip`
  (repeatable), `--engineering <path>` (default `engineering`),
  `--user <path>` (default `docs`), `--no-user-track`. Plus the global
  `--json`, `-v` and `--project-root`. Root: item L.
- **Selections**: start from the defaults (item K), then apply the flags.
  An unknown layer or template, or a malformed flag, is
  `validation.selection`.
- **Config**: when `.lds/config.yaml` is missing, write it in the same
  layout as lds's hand-written file. A golden test: `init` with lds's
  selections writes the bytes of lds's `.lds/config.yaml`. When it exists:
  load it (an invalid file is `validation.config`), and compare the layers
  and tracks that a flag names. A difference is `refusal.config-differs`,
  naming the key, both values and the file. `init` never rewrites it.
- **Scaffold**: for each existing track root and each used layer, the
  README from item G and J. Resolve each template through
  `asset.ResolveIn(root, …)`, so a project override in
  `.lds/assets/templates/` applies. A file that exists is kept as is,
  whatever its content. Create missing folders and files with `safefs`. A
  symlink on a write path is `refusal.unsafe-path`.
- **Manifest** `.lds/manifest.yaml` (decision 2):

  ```yaml
  version: 1
  files:
    - path: engineering/decisions/README.md
      asset: templates/readme-decisions.md
      source: embedded
      template: sha256:…
      vars: {index: "…"}
      rendered: sha256:…
  ```

  Add an entry for each file that `init` creates, sorted by path. Write
  with `ReplaceAtomic`. An invalid manifest is `validation.manifest`. The
  `source` key records when the template came from a project or user
  override; for those, the merge base exists only while the override is
  unchanged (a backlog item, for the export verb).
- **Result**: status `created` when anything was written, otherwise
  `current` ("already current" is a success, exit 0). Human output: one
  `created <path>` line for each file, or `lds init: already current`.
  `--json`: `{"schemaVersion":1, "root", "status", "config":
  "created|current", "created":[{"path","sha256"}], "kept":[paths],
  "manifest": "created|updated|current"}`. When a write fails partway,
  report what was created, then the error.
- Help text says what the command does.
- Tests: table tests and fixture trees (fresh folder, existing config that
  agrees and disagrees, kept README, override template, symlinked folder,
  nested project, rerun is current), and an e2e test for each exit path.
- Check that a fresh `init` passes `lds check` with no errors.

Commit: `feat(init): write the config and scaffold the tracks`.

## Step 6: Run `init` on lds

1. Run `go run ./cmd/lds init` on this repository. Expect `created` for
   about 8 READMEs (the engineering README, six layer READMEs, and the user
   README), plus `.lds/manifest.yaml`. The config is `current`.
2. Read each README. Commit:
   `docs: scaffold lds's READMEs with lds init`.
3. Run it again: it must report `already current`.
4. `lds check` must show no `index.*` advisory. The four `size.list`
   advisories in the brief and the first-steps plan stay.
5. Extend `make docs-check`: run `lds init`, then fail when
   `git status --porcelain` is not empty. Commit:
   `ci: check that lds init is current on lds`.

## Step 7: Try it on a test project (not committed)

Export the test project's adoption branch into the scratchpad with
`git archive`. Do not change the test project's checkout. Run `lds init --project-root <scratch>`, then
`lds check`. Report the results in the PR as findings for the shape route.

## Finish

1. In `nix develop`, all must pass: `make check`, `make docs-check`,
   `toolsmith check .` (no findings), and
   `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...`.
2. Push `feat/init`, and open one PR into `main` with `gh pr create`. Its
   description gives: what each commit does; the output of the checks;
   the choices made without the user; the test project results; the follow-ups.
3. Do not merge it.

## Deferred, with a record

- Page templates and user-track templates: `backlog.md`, item 1, and the
  pinned unported list in the catalog.
- `new` updates a README's index (and its manifest entry): `backlog.md`.
- Merge bases for override templates: `backlog.md`.
- The skill's setup guide (`guide/setup.md`) that drives `init`: with the
  skill router (decision 6).
- Template export and update verbs (decision 2).

## Verification

- Unit and e2e tests for each step, run with `make check`.
- On lds: `lds init` reports `current` after step 6; `lds check` has 0
  errors and no `index.*` advisory; `lds asset templates/readme-decisions.md`
  prints the template with the source `embedded`, and with the source
  `project` when a scratch copy of lds has `.lds/assets/templates/readme-decisions.md`.
- In a scratch folder: `lds init` then `lds check` gives 0 errors; a
  second `lds init` reports `current`; `--layer specs=spec-rfc` against a
  config with `spec-feature` refuses with `refusal.config-differs`.
- `toolsmith check .` is clean at v1.8. CI passes on the PR.
