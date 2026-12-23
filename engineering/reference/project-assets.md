# Project assets

**Date**: 2026-12-15

## Synopsis

```sh
lds [--project-root <root>] <command>
```

A project can replace a shipped asset, such as a page template or a
skill guide, with its own copy in `<root>/.lds/assets/<path>`. The
`<path>` is the name of the shipped asset, such as
`templates/user-guide.md` or `guide/create.md`.

## Global Options

| Option | Short | Description | Default |
| --- | --- | --- | --- |
| `--project-root` | | The project root: the folder whose documents `check` reads, `init` sets up and `new` writes into, and whose `.lds/assets/` replaces shipped assets | The nearest folder, from the current folder upward, that holds `.lds/` |

## Commands

### Resolution order

lds looks for an asset in this order, and uses the first copy that it
finds:

1. the project copy: `<root>/.lds/assets/<path>`
2. the user copy: `$XDG_CONFIG_HOME/lds/<path>`
3. the installed copy: `<prefix>/share/lds/assets/<path>`
4. the copy embedded in the lds binary

A copy replaces the whole shipped asset. lds does not merge the two.
Only names that lds ships resolve, so a project or user copy cannot add
a name. When no folder holds `.lds/`, lds skips the project copy.

### Commands that read the project copy

- `lds asset <path>` prints the asset, and names its source on stderr.
- `lds new` renders a page from the template.
- `lds init` renders the README indexes.
- `lds shape extract` renders a README index that it creates.
- `lds template update` renders the new version of a page from the
  template.

`lds asset update` does not use the project copy as its source. It
replaces a recorded export with the shipped default.

The lds skill reads its guides with `lds asset guide/<mode>.md`, so a
project copy of a guide changes what the skill reads in that project
([ADR-0005](../decisions/0005-one-skill-no-project-copies.md)).

`lds install`, `lds uninstall` and `lds doctor` do not read the project
copy. A project cannot change the skill that `lds install` writes.

### Make and update a copy

- `lds asset export <path>` writes the shipped asset to
  `.lds/assets/<path>` and records it in `.lds/manifest.yaml`. See
  [Asset export](asset-export.md).
- `lds asset update` brings an override up to date with a new shipped
  asset. See [Asset update](asset-update.md).

### Safety rules

- A missing project file falls through to the next copy.
- A symlink below the project root, a file that is not a regular file,
  an unsafe name or a permission error refuses the command.

The caller must trust the project folder and its writers. These checks do not protect against a
writer that changes the folder while lds reads it. They are not a
sandbox.

## Environment Variables

| Variable | Description | Default |
| --- | --- | --- |
| `XDG_CONFIG_HOME` | Parent of the user copy folder, `$XDG_CONFIG_HOME/lds` | `$HOME/.config` |

## Exit Codes

| Code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | An unknown asset name (`not-found.asset`) |
| `2` | Invalid command arguments |
| `3` | An unsafe name, a symlink, a file that is not a regular file, or a permission error (`refusal.unsafe-asset`) |
| `4` | Internal or filesystem failure |

## See Also

- [Asset export](asset-export.md)
- [Asset update](asset-update.md)
- [Template updates](template-update.md)
- [ADR-0003: Find the project root by walking up to .lds/](../decisions/0003-walk-up-project-root.md)
- [Embedded templates and manifest](../decisions/0002-embedded-templates-and-manifest.md)
- [One skill, no project copies](../decisions/0005-one-skill-no-project-copies.md)
