# ADR-0002: Embedded templates, a checked-in project folder and a template manifest

**Status**: accepted

**Date**: 2026-12-09

**Decision-Makers**: Beau Simensen

## Context

lds renders files from templates. A project can override a template at
the project level or at the user level. Each release of lds can change the
templates, and a project can edit the files that lds rendered.
[ADR-0001](0001-restart-lds.md) says that lds never replaces a page's
content, except through the explicit template-update verb. To update a
file safely, lds must know if a project changed the file. lds must also
keep three-way updates possible.

## Decision

lds embeds its templates, keeps a checked-in project folder, and records
each file that it exports or renders in a manifest. The manifest keeps
three-way updates possible.

- **Embedded and resolved just-in-time.** Templates ship in the binary.
  `lds new` and an `asset <path>` verb resolve each template at the time
  of use: project (`.lds/assets/templates/…`), then user
  (`$XDG_CONFIG_HOME/lds/templates/…`), then share, then embedded. This is
  the toolsmith C5.1 and C5.5 chain. lds models the `asset` verb on the
  `asset` verb of a test project, which is also a toolsmith tool.
- **Project folder `.lds/`, checked in.** It holds the config (the track
  roots, and each layer's template or `skip`), the project overrides under
  `assets/`, and the project manifest. The user level has its own
  manifest. [ADR-0003](0003-walk-up-project-root.md) tells how lds finds
  the project root.
- **Export.** An export verb (name not chosen) writes a default template
  to the project or user level as raw bytes. Export never substitutes
  placeholders, so the recorded hash is the template's own hash.
- **Manifest entries.** Each file that lds exports or renders gets an
  entry. Rendered files are the scaffold files from `init` and **every
  page from `lds new`**:

  ```yaml
  path: engineering/decisions/0007-use-sqlite.md
  asset: templates/adr-madr-minimal.md
  template: sha256:…   # the raw template, found in the embedded history
  vars: {number: "0007", title: "Use SQLite", date: "2026-12-07"}
  rendered: sha256:…   # quick test for "unmodified"
  ```

  For exports, `vars` is empty and `rendered` equals `template`.
- **Exact merge base, with no copies.** The binary embeds every released
  version of each template, addressed by sha256. The base of a file is
  `render(template_by_hash, vars)`. The new version is
  `render(new_template, vars)`. Rendering must be plain, deterministic
  `{{name}}` substitution, with no functions, clock or environment. A date
  is a recorded variable.
- **Updates.** When a file still matches its `rendered` hash, it is
  unmodified, and an update overwrites it and updates the manifest. When
  it differs, lds reports it as modified with a diff, and refuses without
  `--force`.
- **Three-way merge: a stretch goal, never blocked.** Embedded history
  plus recorded vars give base, ours and theirs. Do not ship any design
  that loses one of the three.
- **Pages and the "never replaces" rule.** A template change reaches an
  existing page only through the explicit update verb, run on named pages.
  That verb refuses on conflict. No other command touches page content.
- **Manifest upkeep.** A page that is moved or deleted leaves a stale
  entry. `check` reports it, and a mechanical fix-up updates it.

## Consequences

### Positive

- lds finds the exact merge base of a file, and no project stores a copy
  of it.
- An update overwrites an unmodified file safely. It never overwrites a
  modified file without `--force`.

### Negative

- Templates cannot use functions, the clock or the environment.
- The binary must embed every released version of each template.
- A moved or deleted page leaves a stale manifest entry until the
  mechanical fix-up updates it.

### Neutral

- A three-way merge is a stretch goal, not a requirement. The design
  keeps it possible.

## Amendments

### 2026-12-22 - check reports only stale README entries

**Author**: Beau Simensen · **Approved by**: Beau Simensen

This amendment replaces one part of "Manifest upkeep": "`check` reports
it, and a mechanical fix-up updates it."

`lds check` reads only the manifest entries of READMEs. It reports a
recorded README that is missing (`index.readme-missing`), that differs
from its rendered hash (`index.readme-drift`), or that holds a stale
index label (`index.label-stale`). `lds check --fix` drops the entry of
a missing type README when its folder has no page.

A moved or deleted page keeps its entry. No command reports that entry
or updates it yet. The wip backlog entry "Report a stale page entry in the
manifest" (`01MAFYWYM0EGVMCEN3EV6CSGS6`) holds that work.

### 2026-12-22 - The former-ID merge is a mechanical edit

**Author**: Beau Simensen · **Approved by**: Beau Simensen

This amendment narrows one sentence of "Pages and the 'never replaces'
rule": "No other command touches page content."

`lds shape extract` merges the rows of
`engineering/reference/former-ids.md`
([ADR-0004](0004-reviewed-manifest-and-mechanical-extract.md)). That
merge is a mechanical edit, of the kind that
[ADR-0001](0001-restart-lds.md) allows, such as adding an index link. It
is not a change of page content under this rule. Each row comes only from
the `aliases` of a shape manifest that a human reviewed and committed.
The merge replaces only the rows of the sources of that manifest, and it
stops when `lds shape close` removes the manifest.

The page has no manifest entry, so extract does not detect a hand edit
of a row that it replaces. The wip backlog entry "Keep a hand edit of
a former-ID row" (`01MAFYWYMEGW3E8BY94A5JAJW1`) holds that work.
