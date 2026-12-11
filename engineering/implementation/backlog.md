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

## Port the v0.0.8 skeleton's release forms

The v1.8 review found two release forms in the toolsmith v0.0.8 skeleton
that lds does not have. See the note on C6.2 and C6.4 in the
[reconcile record](toolsmith-reconcile.md), section "v1.8 review", and
section E5 of the
[v1.8 evidence](../../evidence/2026-12-10-contract-v1.8.md).

- **The stricter describe pair.** The skeleton's Makefile uses
  `git describe --tags --match 'v[0-9]*.[0-9]*.[0-9]*' --exclude 'v*[!0-9.]*' --dirty`,
  with no `--always`. lds's Makefile and `contrib/release` use
  `--match 'v[0-9]*'`. Use the stricter pair in both files.
- **A plain tag starts a release.** The skeleton's `release.yml` starts
  only on `tags: ['v[0-9]+.[0-9]+.[0-9]+']`. lds's `release.yml` starts on
  any `v[0-9]*` tag. So today, when a person pushes a pre-release tag
  by hand, such as `v1.2.3-rc1`, that tag starts a release.
- **CI caches.** The skeleton's `ci.yml` also restores and saves Nix-store
  and Go caches. Port them with the other forms, or record why not.

Contract v1.8 does not require these forms. Port them before the first
release.
