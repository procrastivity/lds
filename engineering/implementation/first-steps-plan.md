# LDS first steps: plan

**Status:** written 2026-12-09, approved for work. This plan covers the
first three steps from the brief's "Suggested first steps": initialize with
toolsmith, write the first documents commit, and build `check`.

**Read the brief first.** The brief is `RESTART-BRIEF.md`. After step 2 it
is `engineering/implementation/restart-brief.md`. Its "Decided" section is
final: do not reopen it. This plan cites the brief's decisions by number
and does not repeat them. Where this plan and the brief disagree, this plan
wins for the toolsmith steps only (see "Corrections to the brief").

**Approval rule.** The user approved this plan, including these Git and
GitHub actions:
- `main` has one commit, `63a9061 chore: add MIT license`, pushed on
  2026-12-09. It gives the pull request a base. Do not push to `main`.
- Do all of steps 1–3 on the branch `feat/first-steps`. Push that branch
  when you like, and open one pull request into `main` (see "Finish"). Do
  not merge it.

Ask the user before any other action that leaves this repository: a GitHub
ruleset, a tag, a manual workflow run, or a change in `~/Code/toolsmith`.
When the user is not available, do not wait: list the action as a
follow-up in the pull request.

**Working without the user.** The user may not be available. When a choice
comes up that this plan does not settle:
- choose the option that keeps the brief's decisions;
- record the choice in the pull request under "Choices made without the
  user";
- continue.

**Files kept "as is".** Do not rewrite the content of these files:
- the brief (decision 10: "commits this brief, as is");
- this plan;
- `LICENSE`;
- the files that `toolsmith new` generates, apart from the edits that this
  plan asks for.

"As is" protects their content, not their formatting. When a pre-commit
hook (for example `trailing-whitespace` or `end-of-file-fixer`) changes
one of these files, accept the change. Stage the file again and commit. Do
not ask the user, and do not stop. In the pull request, list each file that
a hook changed.

When you are blocked, commit what works, push the branch, and open the pull
request as a draft. Write what blocked you and what you tried.

## Corrections to the brief

The brief's "Initialize with toolsmith" section was tested with toolsmith
`v0.0.3-7-gb109078`. These facts are current on 2026-12-09:

- **toolsmith is v0.0.7** (commit `ad76e4d`). It is installed with
  `nix profile` from `github:procrastivity/toolsmith/unstable`. The old
  `~/.local/bin/toolsmith` is gone. The toolsmith checkout is clean at the
  `v0.0.7` tag. `toolsmith doctor` reports the Claude Code skill as current.
- **The contract is v1.7, not v1.6.** A fresh skeleton still records
  `contractReconciledMinor: 2`. So `toolsmith check` reports one finding:

  ```
  C3.10: manifest --json reconciliation is stale at v1.2; current minor is v1.7
  ```

  The review range is v1.2 → v1.7:
  - v1.3: C8.1–C8.4 (T30, T31)
  - v1.4: C8.5, C3.9 (T32)
  - v1.5: C3.10 (T25)
  - v1.6: C5.5 (T38)
  - v1.7: C4.2, C4.4, C4.6–C4.9 (T40)
- **Go is only in the flake dev shell.** Run every Go step, `make`, and
  `toolsmith check` in `nix develop` (or under direnv, through the
  skeleton's `.envrc`). Outside the shell, `toolsmith check` reports a
  misleading `C3.1: cannot run the manifest verb`.
- **The checklist misses three things:**
  - The root `Short` (`internal/cli/root.go`) and the flake
    `meta.description` use a bare `TODO:`, not `TODO(lds)`. Run
    `grep -rn 'TODO' --exclude-dir=.git --exclude-dir=vendor .`.
  - `README.md` (four lines) and a comment in `flake.nix` say
    `github:OWNER/lds`. Replace `OWNER` with `procrastivity`. Leave the
    `OWNER/${PROJECT}` fallback in `contrib/publish-unstable` as it is: it
    is for dry runs only.
- **The skeleton's first commit is not the repository's first commit.**
  `main` already has the MIT LICENSE commit. The brief's toolsmith step 4
  ("Commit the skeleton as the first commit") now means the first commit on
  `feat/first-steps`. `toolsmith new` keeps an existing `LICENSE`. A
  scratch test on 2026-12-09 showed that it leaves the committed LICENSE
  unchanged, and the text is the same as the skeleton's own.
- **The skeleton now ships `flake.lock`.** `flake.nix` has
  `vendorHash = null`, so there is no hash to paste.
- **The commit-msg hook enforces Conventional Commits**
  (`feat|fix|chore|docs|style|refactor|perf|test|build|ci|revert`).

A scratch run of `toolsmith new` v0.0.7 on a copy of this folder produced
18 new entries. The build, the tests, `go mod vendor` and
`contrib/publish-unstable --dry-run` passed.

## Release tracks (from the skeleton)

- **Unstable: automatic.** `.github/workflows/unstable.yml` runs every day
  at 05:17 UTC on `main`, and on a manual run. It skips a commit that it
  already built. It publishes a prerelease `unstable-<UTC
  yyyymmddHHMM>-<sha7>`, moves the `unstable` branch to a generated binary
  flake, and keeps the newest 10 builds. The workflow reaches `main` only
  when the pull request merges. After that, the daily job runs.
- **Stable: release with `contrib/release vX.Y.Z`.** A pushed `vX.Y.Z` tag
  starts `release.yml`. It builds `lds-darwin-arm64` and `lds-linux-amd64`,
  the installer and `SHA256SUMS`, and creates the GitHub release. The
  `stable` branch and the `bin-vX.Y.Z` tag move only through
  `contrib/promote-stable`, which runs on a maintainer machine.
  `contrib/release` calls it. After a bare tag push, run
  `contrib/promote-stable vX.Y.Z` to catch up.
- **Forge rules: not set up.** On 2026-12-09, `procrastivity/lds` had no
  rulesets. `playbook/release-and-hygiene.md` asks for these:
  - `stable` and `unstable`: no force push, no deletion. Do not require a
    pull request or status checks on `unstable`, because the workflow
    pushes it directly.
  - `v*` and `bin-v*` tags: block deletion, force push and update.
  - `unstable-*` tags: no protection, so pruning can delete them.
- **Token.** The repository's default workflow permission is `read`. Both
  workflows declare `contents: write`, which is enough unless the
  organization caps it.

## Settled for these steps

These choices were made on 2026-12-09. They are not decisions of the
brief, and the shape route or a later ADR can revise them.

- **A. Project root.** `check` walks up to the nearest `.lds/`, and
  `--project-root` overrides it (brief, decision 2). A code comment cites
  brief decision 2. The ADR that records the deviation from C5.5 comes from
  the shape route, as decision 10 plans. Do not write ADR-0002 by hand.
- **B. Index rule.** A folder's `README.md` is its index. When a layer
  folder or a track root has a `README.md`, that README must link every page
  in the folder. When the folder has no `README.md`, `check` gives an
  advisory finding. The rule skips `appendices/` folders,
  because the parent page links each appendix (decision 7).
- **C. Markers.** Templates use `{{name}}` placeholders (decision 2) and
  mark guidance as `<!-- lds: … -->` comments. A leftover placeholder or
  guidance comment is an error. A `TODO:` stub is an advisory finding,
  because decision 11 makes stubs a correct output.
- **D. Config for lds itself.** See step 2.
- **E. Command tree: flat.** lds has no `llm` verbs, so it ships no C8
  shapes, and lds does not need the C8.3 `plumbing` namespace. `check` is a
  top-level verb of kind `plumbing`.
- **F. Toolsmith review records go in `engineering/`.** C7.1 names
  `docs/<matter>/decisions.md`, but `docs/` is the LDS user track. The
  reconcile playbook allows "the receiving repository's equivalent review
  record". Evidence goes in `evidence/` at the root (C7.3).

## Step 1: Initialize with toolsmith

Work in `nix develop`.

1. In `~/Code/lds`, run `git switch -c feat/first-steps`, then
   `toolsmith new`. It works in place and keeps
   `RESTART-BRIEF.md` and this file.
2. Run `git add -A -- . ':!RESTART-BRIEF.md' ':!FIRST-STEPS-PLAN.md'`
   before the first `nix develop`. A flake in a Git repository sees only
   files that Git tracks, so `nix develop` refuses while `flake.nix` is
   untracked.
3. Fill the markers:
   - Root `Short` and flake `meta.description`: "lds — layered
     documentation: scaffold, shape, create and check a project's docs".
   - `README.md`: the "what it is" paragraph; "Design of record" names
     `engineering/` (C7.5). Replace every `OWNER` with `procrastivity`.
   - `assets/templates/skills/claude-code/judgment.md`,
     `assets/agent-guidance.md` and
     `assets/templates/skills/claude-code/description.txt`: short
     provisional text. The skill router comes later (decision 6). Name no
     harness-specific feature (decision 9).
4. Run `CGO_ENABLED=0 go build ./... && go test ./...`, then
   `go mod vendor`, `make hooks` and `make check`.
5. Run `toolsmith check .`. Expect only the C3.10 finding. Step 2b clears
   it.
6. Commit everything except `RESTART-BRIEF.md` and `FIRST-STEPS-PLAN.md`:
   `chore: instantiate the toolsmith chassis`.
7. Do not add the forge rules (see "Release tracks"). List them as a
   follow-up in the pull request.

## Step 2: The first documents commit, by hand

Write the four files from decision 10:

- **`.lds/config.yaml`.** This commit fixes the schema, and `lds init`
  must later report "already current" on it (decision 10).

  ```yaml
  version: 1
  tracks:
    engineering: engineering
    user: docs
  layers:
    decisions:      {template: adr-madr-minimal}
    product:        {template: prd-lean}
    architecture:   {template: architecture-c4-lite}
    specs:          {template: spec-feature}
    reference:      {template: reference-cli}
    behaviors:      skip
    implementation: {template: implementation-tech-stack}
  thresholds:
    code_block_lines: 50
    table_rows: 20
    list_items: 10
  ```

  The template names are lds-old's file names without the extension. lds-old
  has three reference templates (`reference-cli`, `reference-config`,
  `reference-error-catalog`). This config selects one. Revisit that when
  `new` is built. A layer that is `skip` can still take a `path:` key
  later, for the Behaviors move in decision 3.
- **`engineering/decisions/0001-restart-lds.md`.** MADR minimal: Context,
  Decision, Consequences. `**Status**: accepted`, `**Date**: 2026-12-07`.
  It records the restart in a new repository and the split between the
  skill (judgment) and the CLI (mechanics).
- **`engineering/product/vision.md`.** Reshape "What LDS is" and "Why
  restart". Preserve the content, and do not summarize it.
- **`engineering/implementation/restart-brief.md`.** Move the brief there,
  as is. Also move this file to
  `engineering/implementation/first-steps-plan.md`. On 2026-12-09 the
  pre-commit hooks passed on both files with no change. When a hook changes
  one, see "Files kept 'as is'".

Commit: `docs: document lds with lds`.

## Step 2b: Reconcile with contract v1.7

Follow `toolsmith doc playbook/reconcile.md`.

1. Read every clause in the review range (see "Corrections to the brief")
   and the clarifications near it.
2. Record one verdict for each clause in
   `engineering/implementation/toolsmith-reconcile.md`: holds, holds with a
   note, diverges (with a disposition), or not applicable (with the
   reason). Cite contract v1.7 and the lds commit under review.
3. Put the commands and their output in `evidence/2026-12-DD-contract-v1.7.md`.
   For the v1.7 C4 clauses, run the generated binary with a disposable HOME
   and all XDG roots, and with at least two independent apps, as the
   playbook requires.
4. When a clause diverges and the fix is outside this plan, record its
   disposition as "tracked follow-up", and list it in the pull request.
5. Only after the record and the evidence exist, and only when no clause
   diverges: set `contractReconciledMinor` to 7, update any test that pins
   it, and run `toolsmith check .` again. It must be clean. When a clause
   diverges, keep the value at 2, and say so in the pull request.

Expected verdicts, to verify and not to assume:
- C8.1–C8.5: not applicable or holds, because the tree is flat (item E).
- C5.5: holds for the skeleton. `check`'s walk-up (item A) is the known
  deviation; record its disposition as "owner decision, brief decision 2".

Commit: `chore: reconcile with toolsmith contract v1.7`.

This step has the most unknowns. The C4 runtime evidence is real work.

## Step 3: Build `check`

### Surface

- `lds check`, top level, kind `plumbing`, ending in `surface.Annotate`.
- Global flags only: `--json`, `-v`, `--project-root`.
- The human output is one line for each finding:
  `path:line: severity: code: message`, sorted by path, line and code.
- The `--json` payload:

  ```json
  {"schemaVersion": 1, "root": "…",
   "findings": [{"code": "…", "severity": "error|advisory",
                 "path": "…", "line": 12, "message": "…"}],
   "skipped": [{"path": "…", "line": 3, "code": "…", "reason": "…"}],
   "summary": {"errors": 0, "advisories": 0}}
  ```
- Exit codes:
  - 0: no errors. Advisory findings never fail the run.
  - 1: `check.findings-present` (C2.5). The findings stay on stdout.
  - Refusals name the file and the reason: `not-found.project-root` when
    no `.lds/` exists, `validation.config` for a bad
    `.lds/config.yaml`.
- Help text says what the command does, not what it refuses to do.

### Packages

- `internal/project`: the root walk-up and the config loader.
- `internal/markdown`: the ported scanner (code stripping, links, headings,
  slugs).
- `internal/verbs/check`: the command, and one file for each rule group.

Add each error code when its refusal first appears, never in advance
(bootstrap playbook, section 3).

### Commit slices

Each slice has table tests and a fixture tree under `testdata/`.

1. **`feat(check): find the project root and load the config`.** Covers
   item A, the config schema from step 2, and the two refusals.
2. **`feat(check): check links and heading anchors`.** Port the old
   checker (see "Reference: the old checker"):
   - read the roots from the config: the root `README.md`, and both
     track roots;
   - cut the overlay, the hashes and the inventory recheck, and the
     `limitations` text;
   - replace the Linux-only `openat`: use a no-follow open from
     `golang.org/x/sys/unix`, so macOS works too (the old `open_other.go`
     refuses every file);
   - extend the slug to Unicode letters, lowercased, as GitHub does. The
     old code gives up on a whole file when a heading has a non-ASCII
     byte, for example "Diátaxis".
3. **`feat(check): check the layer structure`.** Codes:
   - `layout.unknown-folder` (error): a folder under the engineering root
     that is not a layer, or a page directly in the engineering root other
     than `README.md`;
   - `layout.skipped-layer` (advisory): a folder for a layer that the
     config sets to `skip`;
   - `adr.bad-name` (error): not `NNNN-kebab-title.md`;
   - `adr.duplicate-number` (error);
   - `adr.number-gap` (advisory);
   - `adr.status-missing` and `adr.status-unknown` (error): the
     `**Status**:` line. Accept, case-insensitively: proposed, accepted,
     rejected, deprecated, and `superseded by` followed by a link;
   - `adr.appendix` (error): ADRs never take appendices (decision 7);
   - `appendix.parent-missing` and `appendix.unlinked` (error)
     (decision 7);
   - `index.page-unlinked` (error) and `index.readme-missing` (advisory)
     (item B);
   - `maintenance.copy` (error):
     `engineering/maintenance/{audit,refine,sync,update}.md`, replaced by
     the skill (decision 6). Other files in that folder are not findings.
4. **`feat(check): check page content`.** Codes:
   - `content.placeholder` (error): `{{name}}` outside code;
   - `content.guidance` (error): `<!-- lds: … -->` outside code. This
     plan and the brief show the marker inside backticks, and that is not
     a finding;
   - `content.todo` (advisory): `TODO:` outside code;
   - `size.code-block`, `size.table`, `size.list` (advisory): at or above
     the config thresholds, in a main page, not an appendix (decision 7);
   - `user-reference.no-engineering-link` (advisory): a page in the user
     track's `reference/` with no link into the engineering reference
     (decision 11).
5. **`ci: run lds check on lds's own docs`.** Add the step to
   `.github/workflows/ci.yml`. It must pass on the step-2 documents
   (decision 10).

**Deferred to `new`:** stale template-manifest entries (decision 2). The
manifest does not exist until `init` and `new` write it.

**Not in this version:** lds-old's `{snake_case}` placeholders. The
pattern `\{[A-Za-z_][^{}\n]*\}` catches all of them, but it also matches
braces in prose. Revisit this with the test project fixture.

## Finish

1. Run these in `nix develop`. All three must pass:
   - `make check`;
   - `toolsmith check .`: no findings, or only C3.10 when step 2b kept the
     value at 2. A new verb can bring new findings, so run it again here;
   - `go run ./cmd/lds check`, on this repository.
2. Push `feat/first-steps`.
3. Open one pull request into `main` with `gh pr create`. Its description
   gives:
   - what each commit does;
   - the output of the three checks;
   - the choices made without the user;
   - the follow-ups: the forge rules, the items in "Follow-ups outside this
     repository", and any step-2b divergence.
4. Do not merge the pull request.

## Reference: the old checker

From `~/Code/lds-abandoned`, surveyed 2026-12-09. Port its logic, not its
code structure (brief, "Keep from the old build").

| File | Lines | Content |
| --- | --- | --- |
| `internal/adoption/inventory.go` | 317 | file walk, link extraction, fence and code-span stripping |
| `internal/adoption/validate.go` | 172 | link and fragment resolution, `Finding`, `Validation` |
| `internal/adoption/headings.go` | 132 | heading index and slug |
| `internal/adoption/open_linux.go` | 57 | `openat` with `O_NOFOLLOW` (Linux only) |
| `internal/verbs/review/review.go` | 123 | command and report |
| `internal/adoption/{validate,inventory}_test.go` | 370 | tests |

- **Links:** regex, not a Markdown parser. It strips fenced, indented and
  inline code first, and ignores escaped `\[`.

  ```
  linkPattern       = `(!?)\[([^]\n]+)\](?:\(([^)\n]*)\)|\[([^]\n]*)\])`
  definitionPattern = `^\s{0,3}\[([^]\n]+)\]:\s*(\S+)`
  ```
- **Handles:** inline links, full and collapsed reference links. It
  case-folds labels and collapses their whitespace. The first definition
  wins.
- **Skips:** it records a code for each skip.
  - images, shortcut references, autolinks and HTML links;
  - a target with a scheme or `//`, or with a `?` query;
  - absolute paths, and `..` escapes out of the root;
  - `L12` line fragments, and targets with `(`.
- **Anchors:** ATX headings only. Duplicates get `-1`, `-2`. It has no
  `{#id}` support. It gives up on a file that has an HTML, Setext, indented
  or container heading, or that is over 1 MiB or invalid UTF-8.
- **Slug:** lowercase the text, change each space to `-`, keep
  `a-z 0-9 - _`, and drop the rest. It gives up on non-ASCII bytes, and on
  `*_[]~\<&` outside code spans.
- **Leave behind:** the `overlay` map, `sha256Hex`, the drift recheck, and
  `assess_review.go` (evidence machinery).

## Reference: lds-old audit rules

From `~/Code/lds-old/content/simensen/layered-documentation-system/`.
Decision 6 names `maintenance/audit/audit-ongoing.md` as the spec for
`check`.

- **audit-ongoing.md:**
  - Missing layers are not errors.
  - Every folder needs a README or an index.
  - ADR numbers must be contiguous. It flags the "Proposed" status.
  - It flags TODO stubs.
  - Appendix links and internal links must not be broken.
- **common-audit.md:** orphans are files "not linked from any index or
  README".
- **Thresholds:** `CODE_BLOCK_LINES` 50, `TABLE_ROWS` 20,
  `STEP_LIST_ITEMS` 10, each "at or above". These match decision 7.
- **ADR names:** `NNNN-kebab.md`. ADRs never have appendices.
- **ADR status: the sources disagree.** `templates/adr-policy.md` uses
  proposed, accepted, rejected, deprecated, superseded. The specification's
  lifecycle has Draft and no Rejected. Step 3 accepts the policy list.
- **Required headings:** none per layer. Only the templates imply them
  (MADR minimal: Context, Decision, Consequences). Required headings are
  not in this version of `check`.
- **Template placeholders in lds-old:** `{snake_case}` (the main form),
  `{Title Case}` and prose braces, pipe choices such as
  `{proposed | accepted | …}`, and literals such as `ADR-XXXX` and `(link)`.
  The new templates use `{{name}}` and `<!-- lds: … -->` instead (item C).

## Follow-ups outside this repository

Ask the user before each one.

- `~/Code/toolsmith/feedback/lds.md`:
  1. The marker-file project root (brief, "What happens to the old
     pieces"). It needs a toolsmith DECISIONS.md entry first.
  2. A fresh skeleton is stale at birth: it records v1.2 under contract
     v1.7.
  3. The `toolsmith new` checklist misses the bare `TODO:` markers.
  4. `toolsmith new` leaves `OWNER` in the README and `flake.nix`, though
     it knows the module path.
  5. `toolsmith check` without Go on PATH reports a misleading C3.1
     finding.
- toolsmith's `TOOLS.md`: add the lds row, with the contract version that
  the manifest declares.
- The brief's other items in "What happens to the old pieces" (freeze
  `lds-abandoned`, the wip config and backlog entry) are unchanged.
