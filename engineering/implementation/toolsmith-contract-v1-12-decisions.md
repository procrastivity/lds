# Toolsmith contract v1.12 reconciliation

The external design of record is toolsmith contract v1.12, from
toolsmith v0.1.0 (commit `cceb005`). Read it with
`toolsmith doc CONTRACT.md`.

**Status:** reviewed to contract v1.12. One owner decision on C8.1 is
open.

## The review covers v1.11 and v1.12

The reviewed LDS base is `4f1c81f` on `main`. The manifest records minor
10. The later history rows are v1.11 and
v1.12. The [evidence](../../evidence/2026-12-22-contract-v1.12.md) holds
the commands and their output.

| Clause | Verdict | Evidence | Disposition |
| --- | --- | --- | --- |
| C7.1 (v1.11) | holds with a note: the review records are in `engineering/implementation/`. The earlier records do not have the `-decisions.md` suffix. | E3: no `docs/<matter>/` record exists | This record has the suffix. The earlier records stay unchanged. |
| C7.2 (v1.11) | not applicable: lds is not a port, and it has no port spec | E3 | None. |
| C8.1 (v1.12) | possible divergence: lds ships no flow asset and no `llm` verb, but the skill guides can be an LLM-shaped workflow. `guide/shape.md` has steps, plumbing calls and decision points. | E2 | Owner decision: the wip backlog entry `01MAFZJ9TCY9YYCX0MES0ZA37A`. |
| C8.4 (v1.12) | not applicable while lds ships no flow. The C8.1 decision can change this. | E2: `assets/flows/` does not exist | With C8.1. |
| C8.6 (v1.12) | not applicable while lds ships no flow and has no `plumbing` namespace. No verb uses the `toolsmith` token. The C8.1 decision can change this: C8.6 point 4 requires the grouped layout for a first shape. | E2 | With C8.1. |
| C3.10 | holds: the manifest records minor 12 after this review and its evidence | E4 | None. |

## C8.1 needs an owner decision

The [first review](toolsmith-reconcile.md) found that the skill is not a
C8.1 shape, and it asked for a new look when the guides ship. They ship
now, in `assets/guide/`, and the skill loads them with `lds asset`.

C8.1 says
that a tool that ships an LLM-shaped workflow ships it as a shape. A
missing flow asset does not show that a guide is not such a workflow. The
owner decides. This review does not decide it.

## The clarifications change nothing in lds

The contract text also changed outside the history table. C4.1 now names
`nix profile add`, and the lds README uses that command. C7.4 also names
ADRs as decision IDs. The header now says that an ADR amends the contract.

## Where this stands

This review changes no behavior of lds. C7.1 and C7.2 ask for no change.
The C8 verdicts wait for the owner decision on C8.1, so this review does
not claim that lds conforms to C8. It does not expand the mechanical check
into a full conformance claim.
