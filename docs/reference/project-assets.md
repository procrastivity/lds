# Project assets

**Date**: 2026-12-15

## Overview

A project can replace a template or a skill guide that lds ships. Put
the project's copy in `.lds/assets/`, under the name of the shipped
asset. This page tells where the copy goes and which commands read it.

## Common settings

### `.lds/assets/<path>`

A file here replaces the shipped asset with the same `<path>`, such as
`templates/user-guide.md` or `guide/create.md`. The copy replaces the
whole asset. It cannot add a name that lds does not ship. `lds new`,
`lds init`, `lds shape extract`, `lds template update` and the lds skill
read the copy. `lds install` does not, so a project cannot change the
installed skill.

To start a copy from the shipped asset, run:

```sh
lds asset export templates/user-guide.md
```

To see which copy lds uses, run `lds asset <path>`. It prints one line
on stderr that names the source: `project`, `override`, `default` or
`embedded`.

### `--project-root`

By default, lds uses the nearest folder, from the current folder upward,
that holds `.lds/`. To name another project, pass `--project-root`:

```sh
lds --project-root ../other-project new guide "Back up the data"
```

## Examples

Replace the guide template in one project, then make a guide from it:

```sh
lds asset export templates/user-guide.md
$EDITOR .lds/assets/templates/user-guide.md
lds new guide "Back up the data"
```

---

**Full detail**: [engineering/reference/project-assets.md](../../engineering/reference/project-assets.md)
