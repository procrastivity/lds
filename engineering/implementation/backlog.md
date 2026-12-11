# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## `shape extract` rewrites relative links

`lds shape extract` copies lines verbatim, so a relative link in a moved
range can break, and a link into another source breaks after
`lds shape close`. Today `lds check` reports each one, and the skill fixes
them in the reshape commit (item E and the user's choice in the
[shape plan](shape-plan.md)).

Decide whether `extract` rewrites a relative link so that it resolves from
the target folder. A link to a heading in another source needs a map from
headings to entries.

## Override templates as merge bases

When `init` or `new` renders from a project or user override, the
manifest's `template` hash points at bytes that lds does not keep. When the
override changes, the merge base is lost. See init plan step 5, and
[ADR-0002](../decisions/0002-embedded-templates-and-manifest.md).

Settle this with the template export verb from ADR-0002.

## Port the v0.0.8 skeleton's release forms

The v1.8 review found two release forms in the toolsmith v0.0.8 skeleton
that lds does not have. See the note on C6.2 and C6.4 in the
[reconcile record](toolsmith-reconcile.md), section "v1.8 review", and
section E5 of the
[v1.8 evidence](../../evidence/2026-12-10-contract-v1.8.md).

- **The stricter describe pair.** The skeleton's Makefile uses
  `git describe --tags --match 'v[0-9]*.[0-9]*.[0-9]*' --exclude 'v*[!0-9.]*' --dirty`,
  with no `--always`. lds's Makefile and `contrib/release` use
  `--match 'v[0-9]*'`. Use the stricter pair in both files.
- **A plain tag starts a release.** The skeleton's `release.yml` starts
  only on `tags: ['v[0-9]+.[0-9]+.[0-9]+']`. lds's `release.yml` starts on
  any `v[0-9]*` tag. So today, when a person pushes a pre-release tag
  by hand, such as `v1.2.3-rc1`, that tag starts a release.
- **CI caches.** The skeleton's `ci.yml` also restores and saves Nix-store
  and Go caches. Port them with the other forms, or record why not.

Contract v1.8 does not require these forms. Port them before the first
release.

## A page in the user track root is not indexed

`init` writes the user README with an index for each of the four type
folders: `getting-started`, `guides`, `reference` and `explanation`. A
`.md` page directly in the user track root gets no index line. So
`check` reports `index.page-unlinked` for that page.

Decide whether the user README gets an index for the root pages, or
whether `check` treats a root page differently.

**Source.** `internal/verbs/init`, from step 5 of the
[init plan](init-plan.md).

## `check` misses three index problems

`check` does not report three index problems. A trial of `init` and
`check` on a copy of a real project found two of them. Step 6 of the
[init plan](init-plan.md) found the third:

- **Layer folders that no index links.** `init` keeps an existing
  engineering README and creates the layer READMEs. When the kept README
  does not link the layer folders, nothing links them. The index rule
  covers pages only. Example: an `engineering/README.md` that holds only
  `# Eng`, then `lds init`, then `lds check`, gives 0 findings.
- **Pages in the user-track type folders.** A page such as
  `docs/reference/usage.md`, with no `docs/reference/README.md` and no
  link from `docs/README.md`, gives no `index.*` finding. The index rule
  covers only the track roots and the engineering layer folders.
- **A README that differs from its manifest entry.** `init` keeps an
  existing README and does not compare it with the `rendered` hash in
  `.lds/manifest.yaml`. So a README that a person or a hook changed passes
  `make docs-check`. A deleted README in a layer folder with no pages also
  gives no `check` finding. Only `init` catches it, because it creates the
  file again. [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md) already
  gives `check` the job of reporting stale manifest entries.

Decide which of these `check` reports, and at which severity. For the
first one, `init` could also say when it keeps a root README that does not
link the folders it created.

## Small output and text fixes

- `check` prints line `0` for a finding on a folder or a whole page
  (`path:0: …`). Some editors and quickfix parsers handle line 0 badly.
  Leave the line out, or use 1.
- The engineering README's authority order always lists Behaviors, also
  when the config skips that layer. Decide whether `init` leaves it out.
