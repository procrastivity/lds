# Comparison with lds-old and the old build

**Date**: 2026-12-10

This page compares LDS with its two predecessors: lds-old, the original
methodology, and the old build, `procrastivity/lds-abandoned`. It lists
what LDS keeps from each, and what it fixes in lds-old. The
[vision](vision.md) has a table that compares the two predecessors.

---

## Keep from lds-old

- The seven layers, the authority order (revised in
  [the layers and their authority](layers.md#authority-order)), and "one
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
  inside the migration workflow. The
  [user-track templates](scope.md#user-track-templates) fix this.
- **Naming drift.** Layer 2 is "Vision", but its folder is `product/`.
  Behaviors live in `features/`. The user-track folders are
  `getting-started/` and `guides/`, not tutorials and how-to. The
  [layer names](layers.md#layer-names) fix this.
- **Maintenance workflows are copied into each project.** The copies
  drift from the distribution.
  [ADR-0005](../decisions/0005-one-skill-no-project-copies.md) fixes this.
- **The extraction manifest schema is 1112 lines.**
  [ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md)
  and the manifest format in the [shape route](../specs/shape-route.md)
  fix this.
- **Tooling tiers** (Vale, Log4brains, Structurizr). The
  [scope](scope.md#non-goals) drops them.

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
  v1.6. Toolsmith feedback from a test project says that a fresh skeleton
  is already stale at birth, so reconcile on day one.

[ADR-0001](../decisions/0001-restart-lds.md) records the other lessons from
the old build.

---

## Related Documents

- [Vision](vision.md): what LDS is, and why the project restarted.
- [ADR-0001](../decisions/0001-restart-lds.md): the restart, and the split
  between the skill and the CLI.
- [Retire the old pieces](../implementation/old-pieces.md): what happens to
  the old build and its leftovers.
