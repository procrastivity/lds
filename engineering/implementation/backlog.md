# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## Port the page templates

The [new plan](new-plan.md) settles the open questions of this item, in
its items A and E.

The [init plan](init-plan.md) ships only the README templates. Its step 3
adds a catalog in `internal/templates`. The catalog names every selectable
page template, and a test pins the names that have no template file
yet. This item ports them.

**Source.** lds-old has 17 files in
`content/simensen/layered-documentation-system/templates/`. 16 of them are
page templates:

- decisions: `adr-madr-minimal.md`, `adr-y-statement.md`, `adr-madr-full.md`;
- product: `prd-lean.md`, `prd-epic-based.md`, `product-comparison.md`,
  `product-roadmap.md`;
- architecture: `architecture-c4-lite.md`, `architecture-arc42.md`;
- specs: `spec-feature.md`, `spec-rfc.md`;
- reference: `reference-cli.md`, `reference-config.md`,
  `reference-error-catalog.md`;
- behaviors: `behavior-gherkin.feature`;
- implementation: `implementation-tech-stack.md`.

The 17th file, `adr-policy.md`, is a policy page, not a template. Do not
port it as a template.

The source is not uniform:

- `behavior-gherkin.feature` is Gherkin, not Markdown. Its guidance is in
  `#` comments.
- Most templates use `{snake_case}` placeholders. `product-comparison.md`
  and `product-roadmap.md` use `{PROJECT_NAME}` and `{Title Case}`
  placeholders, such as `{Alternative 1}`. Some templates also use
  free-text placeholders, such as `{brief title}` in the ADR templates.
- The three ADR templates start with an HTML comment that gives the ADR
  change policy.

**Target.** Each template becomes plain Markdown under
`assets/templates/`, with `{{name}}` placeholders and `<!-- lds: … -->`
guidance comments. This is item C of the
[first-steps plan](first-steps-plan.md) and item I of the init plan. Give
each placeholder a `{{snake_case}}` name. Add each template to
`internal/templates/history.lock` (init plan item H).

**User-track templates.** Port the five templates from decision 11 of the
[restart brief](restart-brief.md). They come from the rules in lds-old
`migrate-to-two-track.md`:

- `getting-started`, `guide` and `explanation`: headings and guidance. A
  missing fact is a `TODO:` stub, never an invented fact.
- `reference`: a short narrative summary, with no full flag or variable
  tables. It ends with a `**Full detail**` link into the engineering
  reference.
- `readme`: the root README signpost. Its sections, in this order: intro,
  Install, Quick Start, What you get, Documentation (links to both
  tracks), Development, License. The target is about 80 lines.

Each user-track type has one template, with no alternatives.

**Open questions.** Settle these before the port:

- lds-old let a user select "Both" for Specs, and a combination for
  Reference. The config holds one template for each layer. Decide whether
  a layer can hold more than one template, or whether `new` takes a kind
  for each page.
- The product extras, `comparison` and `roadmap`, are extra page kinds,
  not selections. Decide how the catalog and `new` name them.
- Decide how lds handles a `.feature` page: `check` scans `.md` files only.

**Done when** every catalog entry has a template file, and the pinned list
of unported names in `internal/templates` is empty.

## `new` updates a README's index and its manifest entry

The [new plan](new-plan.md) settles this item, in its item F.

`init` records the `{{index}}` variable of each README in
`.lds/manifest.yaml` (init plan item J and step 5). The manifest entry also
holds the `rendered` hash. When `new` adds a link to a README, the README
no longer matches its `rendered` hash.

Decide how `new` updates the recorded `vars` and the `rendered` hash. Keep
this rule true: `render(template, vars)` rebuilds the file exactly. Also
decide what `new` does when a person changed the README by hand.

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
