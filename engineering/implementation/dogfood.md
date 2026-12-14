# lds documents itself

lds lives in `procrastivity/lds`. lds documents itself with LDS from its
first documents commit.

## Home

The repository is `procrastivity/lds` on GitHub, public, cloned to
`~/Code/lds`. The old build is `procrastivity/lds-abandoned`.
[ADR-0001](../decisions/0001-restart-lds.md) records the restart in a new
repository.

## The first documents commit

The first documents commit is written by hand to the decided layout:

- `.lds/config.yaml`
- `engineering/decisions/0001-restart-lds.md` (the restart and the split
  between skill and CLI)
- `engineering/product/vision.md` (from "What LDS is" and "Why restart")

It also commits the restart brief, as is, as
`engineering/implementation/restart-brief.md`. Layer 7 (implementation)
is the short-lived layer.

## Checks on lds's own docs

- When `check` exists, it runs in CI on lds's own docs.
- When `init` exists, `lds init` on this repository must report "already
  current".
- The manifest records each README as it is: `lds check` reports no
  `index.readme-drift`, `index.readme-missing` or `index.label-stale`
  finding. `make docs-check` tests both.

## Shape fixtures

**The shape route's first fixture is the restart brief.** It mixes about
ten ADR-shaped decisions with evidence and plans. A test project's
decision log is the same kind of job. Shaping it produces ADRs 0002 onward and
retires the brief. A private test project is the second fixture.

**Evidence.** The test project's decision log amends entries in place:
one entry amends an earlier one, and another replaces part of an earlier
one. Parallel branches collide on its sequential IDs.
