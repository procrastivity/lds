# Toolsmith contract v1.10 reconciliation

The external design of record is toolsmith contract v1.10, from
toolsmith v0.0.9-14-gaedf2ef (commit `aedf2ef`). Read it with
`toolsmith doc CONTRACT.md`.

**Status:** reconciled with contract v1.10. The four repository gates pass.

## The review covers C4.6 and the recorded minor

The reviewed LDS base is `2a4ad3be09ef0681be74710f4f09f24805e7282f`.
Its manifest records minor 9. The only later history row is v1.10,
which extends C4.6 through T45. This review also reads C4.4 to C4.8,
because C4.6 uses their receipt, ownership and recovery terms.

T45 applies to component targets. A compiled component that an
otherwise valid receipt does not name owns nothing when none of its
destinations exist. Doctor then reports it `missing`, and a plain
install adds it to the receipt. Content at its destinations keeps the
receipt `incompatible`. Duplicate and unknown receipt components are
`incompatible`.

| Clause | Verdict | Evidence | Disposition |
| --- | --- | --- | --- |
| C4.6 (T45), registered targets | not applicable: `claude-code` is the only registered target, and it is a legacy tree target with no `Plan` | [Evidence E2](../../evidence/2026-12-14-contract-v1.10.md#e2-registered-targets) | None. |
| C4.6 (T45), carried component code | holds with a note after the fix: at the base, the code refused the upgrade safely and changed nothing. No registered target reaches this code. | [E3](../../evidence/2026-12-14-contract-v1.10.md#e3-carried-component-code-before-the-backport) to [E7](../../evidence/2026-12-14-contract-v1.10.md#e7-interrupted-upgrade) | Fix now: backport toolsmith commit `649c028` to `internal/harness`, with tests. |
| C3.10 | holds: the manifest records minor 10 after the review and its evidence | [Evidence E8](../../evidence/2026-12-14-contract-v1.10.md#e8-verification-after-the-marker-change) | None. |

The fix changes no shipped behavior. LDS carries the T40 component code
from the toolsmith skeleton, so a later component target uses it. After
the fix, `plan.go`, `receipt.go` and `operation.go` are byte-identical
to a fresh v1.10 skeleton.

The executable runs use a fixture target in a scratch copy of the
source. The fixture adds one tree and one file-set component in plan
N+1. The runs use disposable `HOME` and XDG roots. They do not cover
other filesystems, macOS or concurrent writers. This review does not
expand the mechanical check into a full contract conformance claim.

## The earlier reviews stay unchanged

The [v1.9 record](toolsmith-contract-v1-9.md) and the
[v1.8 record](toolsmith-reconcile.md) remain historical inputs.
Repository guidance freezes those files, so this review has its own page.
This review changes no ADR, template or dependency.

## Where this stands

The v1.10 review found one divergence, in carried code that no
registered target reaches. The backport fixes it. The
[evidence](../../evidence/2026-12-14-contract-v1.10.md) records the
stale check before the marker change, the runs before and after the
fix, and the clean final gates.
