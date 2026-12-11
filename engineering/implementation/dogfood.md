# lds documents itself

- **xmr's log** amends entries in place (D16 amends D12; D26 replaces part
  of D23), and parallel branches collide on sequential IDs (D25, D26).

10. **Home and dogfood: `procrastivity/lds`, documented with LDS from its
    first documents commit.**
    - The repository is `procrastivity/lds` on GitHub, public, cloned to
      `~/Code/lds`. The old build is `procrastivity/lds-abandoned`.
    - The first documents commit is written by hand to the decided layout:
      `.lds/config.yaml`, `engineering/decisions/0001-restart-lds.md` (the
      restart and the split between skill and CLI), and
      `engineering/product/vision.md` (from "What LDS is" and "Why
      restart"). It also commits this brief, as is, as
      `engineering/implementation/restart-brief.md`. Layer 7 is the
      short-lived layer.
    - When `check` exists, it runs in CI on lds's own docs.
    - When `init` exists, `lds init` on this repository must report
      "already current".
    - **The shape route's first fixture is this brief.** It mixes about ten
      ADR-shaped decisions with evidence and plans, the same kind of job as
      xmr's log. Shaping it produces ADRs 0002 onward and retires the
      brief. xmr is the second fixture.
