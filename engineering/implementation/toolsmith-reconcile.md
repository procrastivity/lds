# Toolsmith contract reconciliation

**Status:** reconciled with contract v1.8 on 2026-12-10. No clause in the
v1.8 range diverges in the code under review. `contractReconciledMinor`
moves from 7 to 8. The v1.7 review (2026-12-09) follows the introduction,
unchanged. The [v1.8 review](#v18-review) is the last section.

This page is lds's review record for the toolsmith contract. The contract
is the external design of record for the chassis: read it with
`toolsmith doc CONTRACT.md`. Contract clause C7.1 names
`docs/<matter>/decisions.md` for this record. In lds, `docs/` is the LDS
user track, so the record lives here, as the reconcile playbook allows
("the receiving repository's equivalent review record"). The
[first-steps plan](first-steps-plan.md) settles this as item F.

## What was reviewed

- **Contract:** toolsmith contract v1.7, from toolsmith v0.0.7 (commit
  `ad76e4d`).
- **lds commit:** `ee2c621` (`docs: document lds with lds`), the tip of
  `feat/first-steps` when the review started. Its code is the chassis
  commit `1a838ce` unchanged: `ee2c621` adds only `.lds/` and
  `engineering/`. The binary under test was built from `ee2c621`.
- **Range:** the manifest recorded minor 2, and the contract is at v1.7.
  The playbook asks for every clause added after v1.2:
  - v1.3: C8.1–C8.4 (T30, T31)
  - v1.4: C8.5, C3.9 (T32)
  - v1.5: C3.10 (T25)
  - v1.6: C5.5 (T38)
  - v1.7: C4.2, C4.4, C4.6–C4.9 (T40)
- **Second app:** `demo`, a fresh `toolsmith new` v0.0.7 skeleton built
  from its own source. It is the fresh-skeleton inspection and the second
  independent app for the C4 runtime evidence.
- **Evidence:** [`evidence/2026-12-09-contract-v1.7.md`](../../evidence/2026-12-09-contract-v1.7.md)
  holds every command and its output. Section numbers below (E1 to E5)
  point to its "Runtime transcript" sections 1 to 5.

## Verdicts

`toolsmith check` audits C3.10 mechanically. It audits no C4, C5.5 or C8
clause, so those verdicts rest on the runtime evidence and the source.

| Clause | Verdict | Evidence | Disposition |
| --- | --- | --- | --- |
| C3.9 | not applicable: lds registers no verb pair, because it has no `plumbing` namespace (plan item E) | E1: no verb carries `alias-of` | — |
| C3.10 | holds: the manifest records a positive integer; after this review it is 7 | E1 shows 2 before the review; `toolsmith check .` is clean after it | — |
| C4.2 | holds with a note | `internal/harness/registry/registry.go`: one table, read by install, uninstall, doctor and help; `namesOf` panics on a duplicate | — |
| C4.4 | holds with a note | E2: `.lds-manifest-stamp.json` holds `toolVersion`, `schemaVersion` and `files`; E4: no receipt under `$XDG_STATE_HOME` | — |
| C4.6 | holds with a note | E2, E2a, E2b: current writes nothing (same mtimes and hashes); a hand edit refuses and names `--force`; a stale tree is reported and refreshed | — |
| C4.7 | holds | E2a, E2c, E3: uninstall refuses on drift, a missing stamp and a bad stamp, and removes only `skills/lds`; doctor gives flat findings | — |
| C4.8 | not applicable: lds ships no splice, emit-only, variant or file-set target | E4: `--recover` answers "applies only to component-plan targets" | — |
| C4.9 | not applicable: lds materializes no data dir | E4: `$XDG_DATA_HOME` stays empty | — |
| C5.5 | holds with a note | E5: `--project-root` changes neither the manifest digest nor the projection; no root is taken from cwd; the `ResolveIn` unit tests pass | owner decision, brief decision 2 (see the note) |
| C8.1 | not applicable: lds ships no LLM-shaped workflow and no `llm` verb | E1: every verb is `plumbing`; `assets/flows/` does not exist | — |
| C8.2 | not applicable: no shape exists, so no shape needs push-down | E1 | — |
| C8.3 | not applicable: no shape binds lds to the namespace, and lds keeps a flat tree (plan item E) | E1: `lds plumbing` is an unknown command | — |
| C8.4 | not applicable: no shape, so no shape name to reuse | E1 | — |
| C8.5 | not applicable: verb pairs exist only where the namespace stands | E1 | — |

## Notes

### C4.2, C4.4 and C4.6: a legacy tree-only target

The one registered target, `claude-code`, is a legacy tree-only row:
`InstallDir`, `Generate`, `Install` and `Uninstall`, with no `Plan`. The
v1.7 component path is optional, and the playbook says a legacy tree-only
target "need not adopt this optional path or move its stamps". So the
v1.7 additions to these clauses (component plans, private receipts, the
component state precedence) do not bind lds today.

The chassis still compiles the component engine
(`internal/harness/{plan,operation,receipt}.go`, and the `Plan` branches in
the install, uninstall and doctor code). No registered target reaches it,
and lds has no test of its own for it. The runtime evidence therefore
covers only the tree path.

On the tree path, `--force` rewrites a current tree, as the install help
says. The C4.6 rule "no writes, even with force" covers component targets
only, and legacy force behavior is unchanged by C4.8.

When lds adds a component target, for example in the Pi or OpenCode ports
(brief decision 9), that change must bring generated-executable evidence
for C4.4 and C4.6–C4.8, and a new review.

### C4.7: doctor and the incompatible state

Doctor reports `modified`, `stale` and `unowned_conflict` with `advisory.*`
codes, which never fail the run. It reports `incompatible` with
`refusal.incompatible-harness-target` and exits 1 through
`doctor.findings-present` (E2c). That matches the clause: only advisory
codes are exempt.

### C5.5: the walk-up root for `check`

The code under review holds: `--project-root` is the only selector, no
command infers a root, and no runtime reader opts in yet.

Step 3 of the first-steps plan builds `lds check`, which walks up from
cwd to the nearest `.lds/`, with `--project-root` as the override (plan
item A). That walk-up infers a root from cwd, which C5.5 forbids. It is a
known, planned deviation:

- **Disposition:** owner decision, brief decision 2.
- **Record:** an lds ADR from the shape route (brief decision 10). Do not
  write it by hand.
- **Upstream:** item 1 of the planned `~/Code/toolsmith/feedback/lds.md`
  asks toolsmith to allow a marker-file root. It needs a toolsmith
  DECISIONS.md entry first.

The next reconciliation must review C5.5 against the walk-up code.

### C8: the projected skill

The planned skill (brief decision 6) loads judgment guides with
`lds asset guide/<mode>.md` at the time of use. It has no verb form,
because the CLI has no model provider. It is therefore not a C8.1 shape.
C8.2's push-down rule still fits the brief's split: every deterministic
step a guide needs is an lds `plumbing` verb. Review C8 again when the
guides ship.

## Untested boundaries

- Same-tool, same-target concurrent mutation. The tree path takes no lock;
  C4.8 asks for one only on the component path.
- macOS. The runs are on Linux only.
- A filesystem failure in the middle of a tree install.

## Where this stands

lds is reconciled with contract v1.7 at `ee2c621`, and
`contractReconciledMinor` is 7. No divergence is open. The `check`
walk-up from step 3 is the one planned deviation, with its owner
decision recorded above.

## v1.8 review

### Scope of the v1.8 review

- **Contract:** toolsmith contract v1.8, from toolsmith v0.0.8 (commit
  `0fc3476`).
- **lds commit:** `238a088`, the merge of PR #1 into `main`. It was the
  tip of `feat/init` when the review started. The binary under test was
  built from it.
- **Range:** the manifest recorded minor 7, and the contract is at v1.8.
  The one later row is v1.8: C1.1, C6.2, C6.4 and C6.5 (T42). T42 adds
  GitLab as a second forge to each clause. C6.2 also accepts a stricter
  describe pair, and it requires the anchored `tag_pattern` when the repo
  has `bin-v*` tags.
- **Also reviewed:** C5.5, against `internal/project/root.go` and `check`,
  as the v1.7 note asks.
- **Comparison:** a fresh `toolsmith new` v0.0.8 skeleton, `demo`, for
  the release files only. v1.8 adds no C4 or runtime clause, so this
  review has no second-app runtime run.
- **Evidence:** [`evidence/2026-12-10-contract-v1.8.md`](../../evidence/2026-12-10-contract-v1.8.md)
  holds every command and its output. E1 to E6 below are its sections.

### v1.8 verdicts

`toolsmith check` audits the **[check]** parts of C1.1, C6.2 and C6.5. It
audits no part of C6.4 or C5.5 (E1).

| Clause | Verdict | Evidence | Disposition |
| --- | --- | --- | --- |
| C1.1 | holds | E2, E3: no `.gitlab-ci.yml`; `CGO_ENABLED=0` is in the Makefile, `ci.yml` and `flake.nix`. The `race` target sets `CGO_ENABLED=1`, because `-race` needs cgo. It builds no shipped binary. | — |
| C6.2 | holds with a note | E2, E3: the Makefile uses `--match 'v[0-9]*'`, an accepted form; `tag_pattern` is anchored; lds has no tags | — |
| C6.4 | holds with a note | E4: `release.yml` starts on a `v[0-9]*` tag push, runs `nix develop --command make check` again, cross-compiles, writes `SHA256SUMS`, names each asset, and uses `RELEASE_NOTES.md` as the body. CI generates the notes. No GitLab pipeline exists. | — |
| C6.5 | holds | E2, E4: `ci.yml` runs `make check` (lint and test), `docs-check`, `race`, `nix build` and a cross-compile matrix, each through `nix develop --command` except `nix build`, as in the skeleton; only `release.yml` publishes; every action is SHA-pinned; no `.gitlab-ci.yml`, so the GitLab rules do not apply | — |
| C5.5 | holds with a note | E6: `check` is the one root reader, and it reads no asset; `ResolveIn` has no caller outside its tests; its tests pass | owner decision, brief decision 2 (see the note) |
| C3.10 | holds: after this review it is 8 | E1 shows 7 before the review; `toolsmith check .` is clean after it | — |

### v1.8 notes

#### C6.2 and C6.4: lds keeps the older accepted forms

lds has no tags yet. The first release from `main` runs
`contrib/promote-stable`, which writes a `bin-vX.Y.Z` tag. The anchored
`tag_pattern` is already in place, so the xmr release-notes bug that T42
names cannot occur.

The v0.0.8 skeleton has two forms that lds does not have (E5):

- The skeleton's Makefile and `contrib/release` use the stricter describe
  pair. lds uses `--match 'v[0-9]*'`, which C6.2 still accepts.
- The skeleton's `release.yml` starts only on a plain `vX.Y.Z` tag. lds's
  `release.yml` starts on any `v[0-9]*` tag. So a pre-release tag that is
  pushed by hand, such as `v1.2.3-rc1`, starts a release for a tag that
  `tag_pattern` does not match. This review did not test the notes that
  git-cliff writes for such a tag. `contrib/release` cuts only plain
  `vX.Y.Z` tags.

v1.8 requires neither form. To port them is optional, and it is not part
of this review.

#### C5.5: the walk-up root in `check`

The code under review:

- `project.FindRoot` (`internal/project/root.go`) takes `--project-root`
  when it is given. It makes the path absolute (relative to cwd), resolves
  its symlinks, and requires a `.lds/` folder in it. Without the flag, it
  walks up from cwd to the nearest folder that holds `.lds/`.
- `check` (`internal/verbs/check/check.go`) is its one caller, through
  `project.Open`. `check` reads the config and the track pages. It reads
  no asset.
- `asset.ResolveIn` has no caller outside its tests. No command reads
  `<root>/.lds/assets/`. The C5.5 rules for an opted-in reader (known
  names, the order, the refusals) hold as in v1.7, and the `ResolveIn`
  tests pass.
- `--project-root` does not change the manifest (E6).

So C5.5 holds for this code: the walk-up selects the root of the
documents, and no project asset read uses it. Brief decision 2 still
calls the walk-up a C5.5 deviation, because it infers a root from cwd. The
disposition does not change:

- **Disposition:** owner decision, brief decision 2.
- **Record:** an lds ADR from the shape route (brief decision 10).
- **Upstream:** item 1 of the planned `~/Code/toolsmith/feedback/lds.md`.

The help text of the global `--project-root` flag
(`internal/cli/root.go`) says "select the project root for runtime asset
reads". `check` also uses the flag to select the document root, and the
help text of `check` says so.

The init plan adds two readers that read project assets:

- **`asset` ([plan item M](init-plan.md), step 4).** It uses the same walk-up as `check`.
  A missing project is not a refusal: `asset` then resolves without the
  project layer, through `ResolveIn("", name)`.
- **`init` (plan item L, step 5).** Its root is `--project-root` when it
  is given, otherwise cwd. It does not walk up, because it creates the
  marker. When cwd has no `.lds/` but an ancestor has one, `init` refuses
  and names that root. It resolves each template through
  `ResolveIn(root, …)`, so a project override applies.

Each reader takes a root from cwd when there is no flag, and reads a
project asset from it. The next reconciliation must review both under
C5.5. Each is expected to diverge, with the same owner decision.

### v1.8 untested boundaries

- The release path. lds has no tag, so `release.yml`, `contrib/release`
  and `contrib/promote-stable` were read, not run.
- The GitLab arms of T42. lds has no GitLab pipeline.
- macOS. The runs are on Linux only.

### Where v1.8 stands

lds is reconciled with contract v1.8 at `238a088`, and
`contractReconciledMinor` is 8. No v1.8 clause diverges. The walk-up root
is still the one planned deviation, with its owner decision. `asset` and
`init` will add project asset readers that the next review must cover.
