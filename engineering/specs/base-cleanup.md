# Base cleanup

**Date**: 2026-12-11

**Status**: draft

## Overview

This draft specifies [BDS-335](https://linear.app/beausimensen/issue/BDS-335).
It discovers retained raw templates that no current entry or saved
recovery state references. It does not implement cleanup or authorize
deleting any current base.

[ADR-0006](../decisions/0006-retain-override-bases.md) retains bases by
hash and prohibits automatic removal. This draft defines a separate
explicit operation. [Asset export](asset-export.md) and all existing
rendering protections stay unchanged.

## Accepted policy

Beau selected discovery of unreferenced bases within one explicitly
selected scope. The user need not name each hash. An explicit project
or user scope is the limit of the operation, not permission to scan
other projects or the rest of the user's configuration.

Live manifest entries and all remaining recovery bundles protect their
required raw bases. If references cannot be read reliably, cleanup cannot
declare a base unreferenced. No automatic collector is authorized.

## Proposed command

```sh
lds base cleanup --scope project|user [--project-root <root>] [--dry-run] [--json]
```

The command name is an engineering proposal. Require scope explicitly.
Reject `--project-root` with user scope. User scope works outside a
project. There is no force flag that bypasses uncertain references.
There is no age filter, expiry policy or interactive confirmation.

Project scope reads `.lds/manifest.yaml`, `.lds/bases/` and `.lds/updates/`.
User scope reads `manifest.yaml`, `bases/` and `updates/` below the user
root. The user root is `$XDG_CONFIG_HOME/lds`, or `~/.config/lds`.

## Behavior

### Read every reference before choosing candidates

Take the shared [scope coordination](recovery-restore.md#scope-coordination-protects-references)
lock before the reference snapshot. Every participating LDS writer holds
that same lock while retaining bases and publishing entries or bundles.
Hold it through deletion and final sync. Preview also reads one stable
snapshot without creating scope files.

Build a protected hash set from these sources:

- Every `template` hash in the scope's live manifest.
- Both entry snapshots of every remaining legacy update bundle.
- Every present before/after entry in new operation metadata.
- Displaced and selected entry states in restore-operation bundles.

This includes [raw export bundles](asset-update.md#raw-export-bundles),
source or variable changes and merge-mode recovery.
Edited file hashes and `merged.md` hashes are not
raw-template references. Recorded entry absence contributes no hash.

Read every entry even when its target page is gone. A stale manifest
entry still protects its base until a separate explicit fix removes it.
Do not infer unreachability from missing pages or matching current output.

Validate metadata structure, supported versions and required entry
snapshots. Payload problems that prevent recovery verification also make
the bundle unverified. Refuse the entire cleanup without deletions when
any remaining bundle or manifest prevents reliable classification.
Do not ignore unfamiliar directories under the recovery root.

For incomplete new operations, inspect all surviving entry snapshots,
but do not assume missing metadata means there were no other references.
The explicit [bundle cleanup](recovery-cleanup.md) force policy can discard
selected unverified recovery data. Only a later base-cleanup invocation
can then recompute references. Never combine those actions implicitly.

### Only valid unreferenced base objects are candidates

Enumerate regular files directly under the selected `bases/` directory.
A valid base name has 64 lowercase hexadecimal characters without the
`sha256:` prefix. Its content hash must match its filename.

Candidate hashes are valid objects outside the protected set. Sort them
lexicographically. Keep every referenced retained object, even when the
running binary embeds the same bytes. Embedded availability can change
between binaries and machines. This version removes unreferenced objects,
not redundant referenced copies.

A malformed filename, symlink, nested directory, special file or hash
mismatch refuses cleanup without deletions. Report the exact object for
manual inspection. Do not turn corruption into deletion authorization.
An absent base store is an empty candidate set, but missing referenced
bases still produce a refusal so cleanup does not hide damaged recovery.

Legacy live-override fallback remains valid for existing recovery. A
missing retained object is not damage when the recorded hash can still
be recovered through embedded history or the existing validated legacy
fallback. Do not retain or rewrite that fallback during dry-run.

### Delete candidates without touching references

Dry-run reports candidates and protected hashes without writes. An
explicit non-preview invocation removes only the discovered candidates.
Recheck candidate identities and hashes under the scope lock before
unlinking them. Sync the base directory after deletions.

Never change live manifest entries, recovery bundles, pages, live
overrides, raw exported assets or embedded history. A project file made
from a user override still owns its retained base in the project scope.
User-export cleanup does not relocate or inspect that project base.

Stop after an unlink or sync error. Read back each attempted candidate
and report removed, remaining or unknown state. Repeated invocation
recomputes references and candidates. It never blindly replays an old list.

## Data schema

There is no new persistent base format or collection ledger. Raw objects
keep their hash-addressed format. The shared recovery entry/absence format
belongs to [restore](recovery-restore.md#data-schema).

Proposed success JSON has `schemaVersion: 1`, `scope`, `root`, `dryRun`
and `bases`. Each base has its hash, relative path, protection reasons
and status: `retained`, `would-remove` or `removed`. Each protection reason
names the manifest entry or recovery selector that requires the hash.
An empty candidate set succeeds without writes.

## Error handling

| Condition | Proposed code and exit |
| --- | --- |
| Invalid scope or flags | Usage, 2 |
| Uncertain references, unsafe object or corrupt base | `refusal.base-cleanup`, 3 |
| Busy scope or observed change | `refusal.recovery-busy` or `refusal.recovery-conflict`, 3 |
| Unlink or sync fails after deletion starts | `internal.base-cleanup-incomplete`, 4 |

Failures keep stdout empty and use the existing error envelope. Include
uncertain sources or read-back candidate states in the error message.
There is no force override for potentially referenced bases.

## Acceptance cases

Use distinct raw hashes A, B, C and D with independently known bytes.
The live manifest references A and B. A retained old entry references C.
Only D is a candidate. Removing the bundle makes C a candidate on the
next run, unless another live or recovery entry still references it.

Further cases must establish these results:

- Two live entries share A. Removing one entry does not make A eligible.
- A proposed-only entry protects its hash after partial update failure.
- A forced restore protects the displaced entry's base independently of its source bundle.
- A missing file with a live entry still protects that entry's template hash.
- Merged output differs from its generated baseline without changing the protected raw hash.
- Unknown recovery versions and incomplete snapshots cause zero deletions.
- A corrupt candidate refuses the whole pass rather than being silently erased.
- Embedded duplicate bytes remain retained while referenced.
- User exports outside a project and project pages from user overrides remain isolated.
- A participating writer cannot publish a new reference during deletion.

## Integration points

Raw-export and restore formats must enumerate every saved entry state.
The [bundle cleanup](recovery-cleanup.md) selection/discard policy is
settled, but its delivered command is not required to specify base cleanup.
No hard delivery dependency on merge, switching or variable migration is
introduced. Each writer must join the coordination protocol before
destructive cleanup can safely run alongside it.

## Open questions

No product policy is unresolved. Command spelling and corruption reporting
are draft engineering choices. TODO: validate the shared directory-lock
proposal on Linux and macOS. Until coordination is proven, cleanup must
not claim safety against concurrent LDS reference writers. Older binaries
and external editors remain outside an advisory locking guarantee.
