# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## Explicit template updates

The user deferred the update verb from the export and base-recovery
Matter. Matter `template-update` now implements the agreed
[first version](../specs/template-update.md). Keep this item until merge.

Implement ADR-0002 updates on named files. Update an unmodified file and
its manifest entry. Report a modified file with a diff and refuse
without `--force`. Preserve base, ours and theirs for a later three-way
merge. Settle the command surface before implementation. No other
command may apply a template change to an existing page.

## Template-update follow-ups

The first version updates rendered pages with their recorded template
identity and variables. It does not switch template types, migrate
variable sets, or update raw exported override assets and guides.
Plan those surfaces separately before implementation.

Automatic three-way merging remains ADR-0002's stretch goal. Recovery
bundles retain its inputs. A restore command and cleanup of recovery
bundles or retained bases need separate designs. No automatic deletion
is authorized by the first-version command.
