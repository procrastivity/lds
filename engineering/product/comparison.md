# Comparison with lds-old and the old build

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

- Generated text is plain Markdown: no punctuation escaping, and no line
  citations in reader-facing pages.
- `check` reports unfilled guidance, `TODO:` stubs and placeholder text.
- Every refusal names the file and the reason. "Already current" is a success.
- macOS and Linux from the first release. Release binaries, an install
  method, and a CI recipe that works outside GitHub Actions.
- Help text says what a command does, not what it refuses to do.

- **Toolsmith:** generate the new repository with `toolsmith new`, and do
  not copy the current chassis. `toolsmith check` on the old build reports
  one finding: its contract reconciliation is at v1.2, and the contract is at
  v1.6. xmr's `engineering/migration/toolsmith-feedback.md` says that a
  fresh skeleton is already stale at birth, so reconcile on day one.
