# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## Explicit template updates

The user deferred the update verb from the export and base-recovery
Matter. Keep the raw export and retained-base work separate from update.

Implement ADR-0002 updates on named files. Update an unmodified file and
its manifest entry. Report a modified file with a diff and refuse
without `--force`. Preserve base, ours and theirs for a later three-way
merge. Settle the command surface before implementation. No other
command may apply a template change to an existing page.
