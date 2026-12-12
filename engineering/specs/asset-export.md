# Asset export and base recovery

**Date**: 2026-12-11

**Status**: accepted

## Overview

Export creates an editable override from a shipped default. It keeps raw
bytes and records their origin. Rendering retains the exact template
bytes needed to recover a base after an override changes.

This feature follows [ADR-0002](../decisions/0002-embedded-templates-and-manifest.md)
and its [non-embedded base extension](../decisions/0006-retain-override-bases.md).
The [command reference](../reference/asset-export.md) gives flags and paths.

## Behavior

### Normal Flow

1. Validate the shipped asset name and destination scope.
2. Read the shipped default, without project or user overrides.
3. Refuse an existing destination and validate the scope's manifest.
4. Retain a base if embedded history cannot recover the raw bytes.
5. Create the asset without replacing an existing file.
6. Write the manifest entry without changing unrelated entries.

Project exports require an LDS project root. User exports work outside a
project and use the user configuration root.

### Base recovery

Before `init` or `new` writes a rendered file, it retains the template
bytes that produced the output. A user override used for a project file
gets a project-local base too. Recovery must not depend on user storage.

Lookup first checks embedded history, then the local store by hash.
For older entries with no retained base, a live asset can supply the
bytes only when its hash matches the recorded hash.

This feature cannot recover bytes lost before base retention existed.
If no source still holds the recorded bytes, the base remains unknown.

Recover a rendered page by applying its recorded variables to the raw
template. An export's base is the raw template itself, without rendering.

Managed README index changes continue to use the recorded template.
They must not apply a later override to an existing README. A missing
or corrupt base keeps the README unchanged with a warning.

## Data Schema

Each export uses the existing manifest fields: `path`, `asset`, `source`,
`template`, `vars`, and `rendered`. The manifest version stays 1.

For an export, `vars` is empty and `rendered` equals `template`. The
`source` identifies the shipped default or embedded bytes, not the
destination scope. Project paths are relative to the project root.
User paths are relative to the user LDS root.

Project export entries may address `.lds/assets/<asset>` only when
their asset name, empty variables and equal hashes identify a raw export.
Other paths inside `.lds/` remain invalid.

The base store contains raw files named by their lowercase SHA-256,
without the `sha256:` prefix. Read the bytes and verify the hash before
using a retained base. Never overwrite a retained file or collect bases
automatically.

## Examples

Export `templates/user-guide.md`, edit the exported template, then run
`lds new guide "First guide"`. The new page records the edited template's
hash and variables. Another template edit must not change the stored
base of the first page.

Export a README template before `init`, customize it, then initialize
the project. Later index changes use that customized version even after
the override changes. They still keep any README that a person edited.

## Edge Cases

An existing destination refuses even when its bytes equal the default.
A refusal does not add or replace a manifest entry.

Shipped asset names follow the existing asset resolver's path rules.
Symlinks below the destination root are refused. An invalid manifest
fails before export creates an asset.

A retained base can exist after a later output write fails. This is
safe because the base is immutable and its hash identifies its bytes.
If manifest writing fails after asset creation, the error names the
created asset. Export never overwrites it on a retry.

## Error Handling

Unknown assets fail with `not-found.asset`. Unsafe names refuse with
`refusal.unsafe-asset`. Unsafe destination paths refuse with
`refusal.unsafe-path`. An existing destination refuses with
`refusal.export-exists`. Invalid scope and manifest data fail validation.

## Integration Points

The CLI registers export under `asset`. Asset resolution supplies only
shipped default bytes. Project manifests record both rendered pages and
raw exports. The shared base store supports rendering and recorded
README template lookup.

## Implementation Notes

Do not change accepted override variables or create-only page behavior.
Only the explicit [template-update verb](template-update.md) applies
changed templates to existing pages.

## Open Questions

None for export and base recovery. The [asset update draft](asset-update.md)
covers existing recorded exports.

## Revision History

2026-12-11: Add raw exports and recoverable non-embedded bases.
