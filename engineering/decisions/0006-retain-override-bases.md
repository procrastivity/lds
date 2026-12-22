# ADR-0006: Retain non-embedded template merge bases by hash

**Status**: accepted

**Date**: 2026-12-11

**Decision-Makers**: Beau Simensen

Extends [ADR-0002](0002-embedded-templates-and-manifest.md) to templates
that embedded history cannot recover. For those templates only, this
decision replaces the rule that projects store no base copies.

## Context

LDS accepts project and user template overrides. Their hashes identify
the bytes that rendered a file, but embedded history does not hold those
bytes. The live override can recover the base only until it changes.

A project must keep its bases when a person edits an override, changes
their user configuration, or moves the project to another machine.
Refusing overrides would remove accepted behavior.

## Decision

Retain raw template bytes by SHA-256 before writing a file that uses them.
Use embedded history when it already holds those bytes. Otherwise, keep
one immutable copy in the project's checked-in `.lds/bases/<sha256>`.
This applies to user overrides too when they render project files.

Raw exports use the same rule. A user export keeps any required base
under `$XDG_CONFIG_HOME/lds/bases/<sha256>` beside its user manifest.
The default user root is `~/.config/lds`.

The existing manifest entry still records the template hash, variables,
and rendered hash. Recovery reads embedded history or the retained raw
bytes, checks their hash, and renders them with the recorded variables.
It never substitutes the latest override for a missing or corrupt base.
Existing entries can still use a live override whose hash matches.

Do not remove retained bases automatically. A base can serve several
manifest entries. An absent or corrupt base must not authorize a page
overwrite or an index rewrite.

`lds asset export <path>` writes raw shipped defaults at project or user
scope and refuses to overwrite any existing file. The explicit update
verb remains deferred. This decision does not permit export, `init`, or
`new` to apply a changed template to an existing page.

## Consequences

### Positive

- Project bases survive override edits and moves between machines.
- Several rendered files share one retained template copy.
- Existing project and user overrides remain accepted.

### Negative

- Projects store non-embedded bases and must keep them in version control.
- Retained bases accumulate until a separate cleanup design exists.

### Neutral

Embedding released templates remains the preferred storage for shipped
bytes. Deterministic rendering and all other ADR-0002 rules stay in effect.

## Amendments

### 2026-12-11 - Template update implements the deferred work

**Author**: Beau Simensen · **Approved by**: Beau Simensen

The export Matter deferred explicit updates to separate work.
The [template-update command](../specs/template-update.md) implements that
follow-up for named rendered pages. Export, `init` and `new` keep their
existing protections. The base-retention decision stays in effect.
