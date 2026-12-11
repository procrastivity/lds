# ADR-0005: One projected skill loads its guides, with no copies in projects

- **Maintenance copies drift.** All three carry `maintenance/{audit,refine,sync,update}.md`.
  `refine.md` is 189, 507 and 533 lines in xcind, scind and bizapps.

6. **Maintenance: mechanics go to the CLI, and judgment goes to one projected
   skill with guides loaded at the time of use. No copies in projects.**

   | lds-old workflow | New home |
   | --- | --- |
   | `audit.md`, `audit/audit-ongoing.md`, `audit/common-audit.md` | `lds check`. `audit-ongoing.md` is in effect its specification. |
   | `audit/audit-migration.md` | `lds shape validate` and the parity check (decision 5) |
   | `update.md` and `sync.md` | One skill mode, **drift**. Its trigger is a known change or a sweep. It finds the authoritative doc, edits it, then cascades. |
   | `refine.md` | Skill mode **refine** (placement, duplication, ADR coverage, clarity). Thresholds and required headings go to `check`. |
   | `create.md` | Skill mode **create**: classify, check conflicts, run `lds new`, cross-link, update related docs |
   | `migrate-to-two-track.md` phases 6–8 | Skill mode **accuracy**: re-read user pages against real behavior |

   The skill also has the **setup** mode (the `init` interview) and the
   **shape** mode (draft the manifest, then reshape).
   - `lds install <harness>` projects **one `lds` skill**. It has a short
     router and loads each mode's guide on demand with
     `lds asset guide/<mode>.md`.
   - That call resolves project, then user, then embedded (decision 2). A
     project overrides a guide with `.lds/assets/guide/<mode>.md`, and the
     export manifest tracks the file. A project cannot change the projected
     skill itself, because toolsmith C5.5 says project assets "MUST NOT
     affect … install".
   - `check` reports existing `engineering/maintenance/{audit,refine,sync,update}.md`
     copies as replaced by the skill. A human removes them. Project-specific
     files, such as xcind's `releasing.md`, stay.

   - From day one, the skill text names no harness-specific feature. It uses
     only `lds …` commands and guides loaded with `lds asset`, so the ports
     need no skill rewrite.
