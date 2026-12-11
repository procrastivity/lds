# Toolsmith contract v1.9 reconciliation

The external design of record is toolsmith contract v1.9, from toolsmith
v0.0.9 (commit `9c94a1d`). Read it with `toolsmith doc CONTRACT.md`.

**Status:** reconciled with contract v1.9. The four repository gates pass.

## The review covers C6.5 and the recorded minor

The reviewed LDS base is `4cb9dee694368699b0121a12a74c5c39b0a06486`.
Its manifest records minor 8. The only later history row is v1.9,
which extends C6.5 through T43. This review also reads the full C6.5
clause and its nearby clarifications.

T43 requires a literal `@sha256:` digest for service and container
images. On GitHub, it covers job containers, service images and
`uses: docker://` steps in `ci.yml` and `release.yml`.

| Clause | Verdict | Evidence | Disposition |
| --- | --- | --- | --- |
| C6.5 | holds with a note after the fix: neither workflow uses container or service images. Actions have SHA pins. CI verifies and does not publish. | [Evidence E2](../../evidence/2026-12-11-contract-v1.9.md#e2-workflow-review) | Run the Nix build through the dev shell, as the full clause requires. |
| C3.10 | holds: the manifest records minor 9 after the review and its evidence | [Evidence E3](../../evidence/2026-12-11-contract-v1.9.md#e3-verification-after-the-marker-change) | None. |

CI runs lint, tests, `nix build` and cross-compilation through the Nix
dev shell. The Nix build previously ran directly. This review changes
that invocation to `nix develop --command nix build`. Of the two reviewed
workflows, only the release workflow publishes, on its tag trigger.
This review does not expand the mechanical check into a full contract
conformance claim.

## The earlier review stays unchanged

The [v1.8 record](toolsmith-reconcile.md) remains a historical input.
Repository guidance freezes that file, so this review has its own page.
No ADR changes, template changes or dependency changes are needed.

## Where this stands

The v1.9 source review found no divergence in the reviewed range.
The [evidence](../../evidence/2026-12-11-contract-v1.9.md) records the
stale check before the marker change and the clean final gates.
The parallel Matter branches still need this common prerequisite and
their own checks on their final combined heads.
