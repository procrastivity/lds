# ADR-0003: Find the project root by walking up to .lds/

**Status**: accepted

**Date**: 2026-12-09

**Decision-Makers**: Beau Simensen

## Context

lds keeps its project folder `.lds/` checked in
([ADR-0002](0002-embedded-templates-and-manifest.md)). A command must find
the project root. Toolsmith contract C5.5 says that a tool "MUST NOT infer
a root from cwd, Git metadata, or environment".

## Decision

lds finds the project root by walking up to the nearest `.lds/`.
`--project-root` overrides it.

This deviates from toolsmith contract C5.5. This ADR records the
deviation.

## Consequences

### Positive

- An lds command that runs in a subfolder of a project finds the project
  root.

### Negative

- lds does not obey toolsmith contract C5.5.

### Neutral

- lds filed the deviation as feedback to toolsmith. Toolsmith PR #14
  added `feedback/lds.md` with item 1, and toolsmith merged the PR.
  Item 1 says:
  "Allow a marker-file project root. A tool MAY take the root from the
  nearest ancestor that contains `.<tool>/`, and `--project-root`
  overrides it."
- Item 1 relaxes C5.5, so it needs a toolsmith DECISIONS.md entry first.
