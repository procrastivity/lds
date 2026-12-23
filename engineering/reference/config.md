# Project config

**Date**: 2026-12-22

---

## Configuration file

`.lds/config.yaml` holds the choices of one project. Commit it to git.
`lds init` writes it once and never changes it. Edit the file to change a
choice.

These `lds init` flags set the first values:

| Flag | Sets |
| --- | --- |
| `--engineering <path>` | `tracks.engineering` |
| `--user <path>` | `tracks.user` |
| `--no-user-track` | Leaves out `tracks.user` |
| `--layer <layer>=<template>` or `--layer <layer>=skip` | One layer. Repeat the flag for more layers |

No flag sets `layers.<layer>.path` or `thresholds`. When the file exists
and a flag disagrees with it, `lds init` refuses with
`refusal.config-differs`. No environment variable sets a value.

---

## Top-level keys

| Key | Type | Required | Default | Description |
| --- | --- | --- | --- | --- |
| `version` | whole number | yes | - | The schema version. Only `1` is valid |
| [`tracks`](#tracks) | mapping | yes | - | The root folder of each track |
| [`layers`](#layers) | mapping | yes | - | The choice for each engineering layer |
| [`thresholds`](#thresholds) | mapping | no | See below | The limits of the size findings |

---

## `tracks`

| Key | Type | Required | `lds init` writes | Description |
| --- | --- | --- | --- | --- |
| `engineering` | path | yes | `engineering` | The root of the engineering track |
| `user` | path | no | `docs` | The root of the user track. Without this key, the project has no user track |

The two paths must not overlap.

---

## `layers`

The mapping must name all seven layers. The value of a layer is `skip`, or
a mapping with these keys:

| Key | Type | Required | Default | Description |
| --- | --- | --- | --- | --- |
| `template` | string | yes | - | The template of the layer, from the next table |
| `path` | path | no | `<tracks.engineering>/<layer>` | The layer folder, from the project root. It must not overlap `tracks.user` |

| Layer | `lds init` writes | Other templates |
| --- | --- | --- |
| `decisions` | `adr-madr-minimal` | `adr-y-statement`, `adr-madr-full` |
| `product` | `prd-lean` | `prd-epic-based` |
| `architecture` | `architecture-c4-lite` | `architecture-arc42` |
| `specs` | `spec-feature` | `spec-rfc` |
| `reference` | `reference-cli` | `reference-config`, `reference-error-catalog` |
| `behaviors` | `skip` | `behavior-gherkin` |
| `implementation` | `implementation-tech-stack` | `implementation-plan` |

---

## `thresholds`

[`lds check`](check.md#content) gives an advisory finding for a block at
or above its limit.

| Key | Type | Required | Default | Finding |
| --- | --- | --- | --- | --- |
| `code_block_lines` | whole number | no | `50` | `size.code-block` |
| `table_rows` | whole number | no | `20` | `size.table` |
| `list_items` | whole number | no | `10` | `size.list` |

Each value must be greater than 0.

---

## Validation rules

- A missing, empty or invalid file is a `validation.config` error, and the
  command exits 1. The message names the file, and the line when it is
  known.
- An unknown key or a duplicate key is an error.
- A path is relative, clean and inside the project root, with forward
  slashes. It must not be `.`, and must not be inside `.lds/`.

---

## Complete example

This project moves the decisions layer and skips the behaviors layer:

```yaml
version: 1
tracks:
  engineering: engineering
  user: docs
layers:
  decisions:      {template: adr-madr-minimal, path: adr}
  product:        {template: prd-lean}
  architecture:   {template: architecture-c4-lite}
  specs:          {template: spec-feature}
  reference:      {template: reference-cli}
  behaviors:      skip
  implementation: {template: implementation-tech-stack}
thresholds:
  code_block_lines: 50
  table_rows: 20
  list_items: 10
```

---

## See Also

- [Check](check.md)
- [Project assets](project-assets.md)
- [The skill and the CLI](../architecture/skill-and-cli.md)
