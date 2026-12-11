# The shape route

4. **Confidence folders: none. Confidence is a manifest field only.**
   - No `migration/` or `blackhole/` folder is ever written.
   - Each manifest entry carries `confidence` (high, medium or low) and
     `reason`. Both are review aids, and they do not route content.
   - The CLI computes coverage per source file, flags overlaps, and lists
     every line that no entry covers.
   - `extract` refuses until every line of every source has a target or an
     `excluded` entry with a reason. The skill and the human resolve the
     gaps first.
   - The shape workspace is `.lds/shape/`. It is not named `migration/`,
     which avoids the clash with xmr's own `engineering/migration/`.
   - The old "suggest heuristic updates" output is dropped. The
     classification guidance lives in the projected skill.

   ```yaml
   version: 1
   sources:                        # written by `lds shape scan`, never by the model
     engineering/migration/decisions.md: {sha256: "…", lines: 812}
   entries:
     - id: d01-one-binary
       from:                       # ordered; one item is the normal case
         - {file: engineering/migration/decisions.md, lines: 12-48}
       to: engineering/decisions/0001-one-binary-carries-all-skills.md
       title: One binary carries all the skills   # optional
       confidence: high            # review aid only (decision 4)
       reason: chooses between alternatives; expensive to reverse
   excluded:
     - {file: engineering/migration/decisions.md, lines: 400-430, reason: C3 audit record, not a decision}
   ```

   - **`validate`** checks four things:
     - Coverage: placed lines plus excluded lines equal every line.
     - No overlaps.
     - No duplicate `to`. To merge several sources into one page, use
       several `from` items.
     - Hash freshness: a changed source needs a new `scan`.

   - **Extracted pages get no template-manifest entry** (decision 2),
     because no template rendered them.
   - **Close-out (`lds shape close`)** deletes the fully covered sources
     and `.lds/shape/`. Git keeps the history. ADR numbers are chosen in
     the manifest's `to` paths, so the close-out does not renumber.

- **Confidence folders.** No `blackhole/` was ever committed. `.migration/`
  was deleted after each shape. scind's guide still describes both folders.
  xmr's own `engineering/migration/` (a port record) clashes with the name.
