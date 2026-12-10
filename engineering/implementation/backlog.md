# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## The ADR change policy goes into the skill

lds-old's `templates/adr-policy.md` gives the ADR change policy: the
status values, and when to amend, supersede or extend an ADR. The three lds-old ADR templates started with the same policy in an HTML
comment. The port removed that comment (item E6 of the
[new plan](new-plan.md)), so no lds file gives the policy now.

Put the policy in the skill's guide for page creation, with the rule for
ADR numbers from item C of the new plan: never use a number again.

**Settled by** the [shape plan](shape-plan.md), item H.

## `check` scans `.feature` files

`lds new behavior` writes `<slug>.feature` in the behaviors folder, and the
behaviors README index lists `.feature` files. `check` scans `.md` files
only. So a `.feature` page that no README links gives no `index.*`
finding, and the `# lds:` guidance in it gives no `content.guidance`
finding.

Decide which index and content rules apply to a `.feature` file, and add
them to `check`.

**Source.** Item F of the [new plan](new-plan.md).

**Settled by** the [shape plan](shape-plan.md), item G.

## Fixed page names as skill guidance

lds-old used fixed file names for some pages, such as `vision.md`,
`tech-stack.md`, `cli.md` and `comparison.md`. `lds new` makes the file
name from the title, and `--slug` sets another name (item A of the
[new plan](new-plan.md)). Put the lds-old names in the skill as guidance,
so that an agent passes the usual `--slug` for these pages.

**Settled by** the [shape plan](shape-plan.md), item H.

## The parent's manifest entry after `new appendix`

`lds new appendix` adds a link line to the parent page, and does not change
the parent's manifest entry (item G of the [new plan](new-plan.md)). So
when lds rendered the parent, the parent no longer matches the `rendered`
hash of its entry.

Decide how lds records this change: update the entry, mark it, or let
`check` accept it.

**Settled by** the [shape plan](shape-plan.md), item Context ("Parent entry after `new appendix`: no change").

## Override templates as merge bases

When `init` or `new` renders from a project or user override, the
manifest's `template` hash points at bytes that lds does not keep. When the
override changes, the merge base is lost. See init plan step 5, and
decision 2 of the restart brief.

Settle this with the template export verb from decision 2.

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
  file again. Decision 2 of the [restart brief](restart-brief.md) already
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
