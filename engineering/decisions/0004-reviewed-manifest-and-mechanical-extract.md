# ADR-0004: Shape existing docs through a reviewed manifest and a mechanical extract

5. **Shape manifest: YAML, five entry fields, and git as the approval.**
   It lives at `.lds/shape/manifest.yaml`.

   - **The division of work:**
     - `scan` (CLI) writes `sources`.
     - The skill drafts `entries` and `excluded`.
     - A human reviews the manifest as a git diff and commits it. The
       commit is the approval, so there are no status, review-log or
       approval fields.

   - **`extract`** copies the ranges verbatim. It joins several `from`
     items with one blank line. Its only transform: `title` adds an H1 and
     shifts the headings so the shallowest becomes H2. It refuses to
     overwrite an existing file.
   - **Exact parity.** For each target, the output lines must equal the
     range lines, plus the separators, plus the title lines. This replaces
     the old ±10% variance.
   - **No attribution comments** in pages. The manifest and the commit
     message record the origin.
   - **Reshape is a separate step.** Normalizing a page to its layer's
     template is a skill pass after extraction, under "preserve, don't
     summarize". It goes in its own commit, so the diff shows exactly what
     changed. lds-old's `transform`, `summarize`, `field_mappings`,
     per-layer manifest copies, summaries and warnings are dropped.
