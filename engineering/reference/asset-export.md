# Asset export

**Date**: 2026-12-11

## Synopsis

```sh
lds asset export <path> [--scope project|user] [--project-root <root>] [--json]
```

Export writes a shipped default as raw bytes. It does not substitute
placeholders or copy a project or user override. The destination file
must not exist. There is no overwrite flag.

## Global Options

| Option | Short | Description | Default |
| --- | --- | --- | --- |
| `--project-root` | | Select the project root | Nearest ancestor with `.lds/` |
| `--json` | | Write the success result as JSON | `false` |
| `--verbose` | `-v` | Enable extra diagnostics | `false` |
| `--help` | `-h` | Show command help | |

## Commands

### `asset export`

`<path>` is a shipped asset name, such as `templates/user-guide.md` or
`guide/create.md`. It follows the same name rules as `lds asset <path>`.

`--scope` selects `project` or `user`. The default is `project`.

| Scope | Asset destination | Manifest | Retained bases |
| --- | --- | --- | --- |
| Project | `.lds/assets/<path>` | `.lds/manifest.yaml` | `.lds/bases/<sha256>` |
| User | `<user-root>/<path>` | `<user-root>/manifest.yaml` | `<user-root>/bases/<sha256>` |

Project paths are relative to the selected root. User scope does not
require a project. The user root is `$XDG_CONFIG_HOME/lds`, or
`~/.config/lds` when `XDG_CONFIG_HOME` is unset.

```sh
lds asset export templates/user-guide.md
lds asset export templates/readme-engineering.md --project-root ./project
lds asset export guide/create.md --scope user
```

On success, text output names the file and scope. JSON output has
`schemaVersion`, `scope`, `path`, `file`, `source`, `sha256`, and
`manifest`. `file` and `manifest` are absolute paths. `sha256` has no
prefix. `source` is `default` or `embedded`.

An exported entry has empty `vars` and equal `template` and `rendered`
hashes. Rendering from an edited override creates a separate page entry
and retains the exact edited template as its base.

## Environment Variables

| Variable | Description | Default |
| --- | --- | --- |
| `XDG_CONFIG_HOME` | Parent of the user LDS root | `$HOME/.config` |

## Exit Codes

| Code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | Validation failure or missing asset or project |
| `2` | Invalid command arguments |
| `3` | Refusal, including an existing destination or unsafe path |
| `4` | Internal or filesystem failure |

## See Also

- [Export and base recovery specification](../specs/asset-export.md)
- [Retained override bases](../decisions/0006-retain-override-bases.md)
- [Deferred template updates](../implementation/backlog.md#explicit-template-updates)
