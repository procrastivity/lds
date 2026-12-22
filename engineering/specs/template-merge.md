# Template merge

**Date**: 2026-12-11

**Status**: draft

## Overview

This draft specifies [BDS-332](https://linear.app/beausimensen/issue/BDS-332).
It extends the shipped [template update](template-update.md) with opt-in
three-way merging. No merge implementation exists in this change.

[ADR-0002](../decisions/0002-embedded-templates-and-manifest.md) preserves
the three inputs. [ADR-0006](../decisions/0006-retain-override-bases.md)
keeps non-embedded raw templates recoverable. Neither requires unattended
merging. This draft does not change other commands' page protections.

## Accepted policy

Beau selected these rules:

- Require explicit `--merge` opt-in.
- Reject `--merge` with `--force` before writes.
- Use deterministic, line-based merging without semantic rewriting.
- Refuse the whole batch without writes if any target conflicts.
- Save exact intended merged output in `merged.md` before replacement.

Combine edits to separate lines and accept identical edits once. Do not
use an LLM or infer Markdown meaning. The policy applies to rendered
text pages regardless of their filename.

## Proposed command

```sh
lds template update <page>... --merge [--dry-run] [--project-root <root>] [--json]
```

Without merge opt-in, the shipped replacement contract stays unchanged.
Merge mode retains named-page eligibility, deduplication and strict
recorded-variable rendering. It does not switch templates, change
variables or update raw exports. Those have separate designs.

## Behavior

### Preflight computes every merge

1. Read every target and its recorded entry under the update contract.
2. Recover and validate the old raw template, then render the base.
3. Resolve the current recorded template and render the proposed bytes.
4. Merge base, current page and proposed rendering with the rules below.
5. Report every target and its current-to-merged diff or conflict ranges.
6. Refuse the batch if any target is ineligible or conflicts.

Refusal and dry-run write no pages, manifests, bases or recovery data.
Conflict diagnostics go to command output, never to page files. Force
cannot override a merge conflict because the flags are mutually exclusive.

### Line edits have a stable alignment

The following algorithm is an engineering proposal within the accepted
line-based policy. It fixes ambiguous alignment without interpreting text.

Split bytes after each LF, retaining terminators in the line tokens.
A final unterminated line is a token. Empty input has no tokens. CRLF
and LF remain different bytes. Do not normalize whitespace or encoding.

For each side, compute a longest common subsequence against base tokens.
Choose the lexicographically earliest sequence of matching index pairs
when several longest sequences exist. Indices compare base first, then
side. The unmatched spans between matches define the edit hunks.

Each hunk replaces a half-open base-line range with exact side tokens.
An insertion has an empty range at a line boundary. Merge the two hunk
streams in base order using these rules:

- Equal ranges with equal replacement bytes contribute one edit.
- Disjoint nonempty ranges contribute both edits, including adjacent ranges.
- Different insertions at the same boundary conflict.
- An insertion inside a replaced range conflicts.
- An insertion at a replaced range's endpoint stays outside that range.
- Other overlapping ranges conflict, including deletion versus editing.

At a shared endpoint, emit the boundary insertion between the adjoining
ranges. Copy all other base tokens unchanged. Equal complete side bytes
are a clean result even if alignment would split them differently.
When one side equals the base, the result is the other side.

This deliberately does not combine different words edited on the same
line. Complexity and implementation library choice remain engineering
work. They must not introduce a user-facing size quota without approval.

### A clean merge advances the generated baseline

The manifest keeps schema 1. Keep the recorded asset and variables.
Advance `source` and `template` to the resolved new raw template. Set
`rendered` to the hash of the unedited proposed rendering, not the merge.

The written page contains the merged bytes. Preserved local edits remain
detectable against the new generated baseline. This follows ADR-0002's
exact-base rule. It does not label local edits as generated content.

If neither the entry nor page bytes would change, return `current` and
write nothing. A repeated merge can therefore be current even when the
page differs from its generated baseline. A provenance-only change still
updates the entry and retains recovery data.

### Retention precedes application

Retain both raw templates under the existing history/base rules. Save all
changed targets before the first page replacement. Keep the five existing
files with their existing meanings and add `merged.md`.

`theirs.md` remains the unedited new rendering. `after.yaml` describes its
generated baseline. `merged.md` is the exact intended page content.
The draft [recovery format](recovery-restore.md#data-schema) identifies
merge operations and protects the saved files with hashes.

Recheck observed page and manifest bytes before replacement. Preserve
permission bits. Replace each page atomically and update only its entry
before proceeding. Keep successful entries on partial failure. This is
not a batch filesystem transaction.

## Output and errors

Use the existing update success envelope and per-page statuses. Add
`mode: merge` at the top level. A successful changed target has a diff
against the intended merged output and its recovery location.

For conflicts, report the target and 1-based base-line ranges. For an
insertion, report its boundary from 0 through the base line count.
Include base, ours and theirs conflict excerpts with explicit labels.
JSON failures keep the standard error envelope and empty stdout.

| Condition | Proposed result |
| --- | --- |
| Merge and force together | Usage error, exit 2 |
| Ineligible target | `refusal.template-update`, exit 3 |
| Any merge conflict | `refusal.template-merge`, exit 3, whole batch unchanged |
| Observed change before retention | Existing update-conflict refusal |
| Retention failure | Existing update-recovery error, targets unchanged |
| Application failure | Existing update-incomplete error, read back state |

After application failure, compare proposed page bytes with `merged.md`.
Compare the proposed entry with `after.yaml` independently. Never assume
that a rename error means the page stayed unchanged.

## Acceptance cases

For these examples, each token shown is one line ending in LF.

| Base | Ours | Theirs | Expected |
| --- | --- | --- | --- |
| `A B C` | `X B C` | `A B Y` | `X B Y` |
| `A B C` | `A X C` | `A X C` | `A X C`, once |
| `A B C` | `A X C` | `A Y C` | Conflict, no writes |
| `A B` | `A X B` | `A Y B` | Conflict at boundary 1 |
| `A B C` | `A C` | `A X C` | Delete/edit conflict |
| `A B C` | `X B C` | `A Y C` | `X Y C`, adjacent edits |

Permanent implementation tests must also cover these observable results:

- One conflicting target leaves a neighboring clean merge untouched.
- CRLF, missing final LF and repeated lines follow the token/alignment rules.
- Both override scopes recover exact bases after live overrides change.
- A merged page keeps a generated hash different from preserved local edits.
- Repeating an unchanged merge creates no bundle or manifest write.
- Source-only changes retain both entries even when page bytes match.
- Retention failure writes no target, and partial application reports both components.
- Saved merged output differs from `theirs.md` and survives later template changes.

## Integration points

The update verb owns merge preflight and application. The renderer and
base store keep their existing contracts. [Restore](recovery-restore.md)
uses saved output rather than re-merging. [Bundle cleanup](recovery-cleanup.md)
and [base cleanup](base-cleanup.md) remain independent explicit commands.

## Later work: edited exports

This draft covers rendered pages only. `lds asset update` also does not
merge an edited export: it refuses, or `--force` replaces the file after
it saves the recovery data. A later version can use the same merge rules
there. Its inputs are the retained base in `.lds/bases/`, the file and the
new shipped default.

## Open questions

No product policy is unresolved. The algorithm and output additions are
draft engineering choices for review. The shared recovery format and
coordination proposal require validation before implementation acceptance.
