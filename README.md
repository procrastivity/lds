# lds

lds gives a project layered documentation in two tracks. `engineering/`
holds the design of record in up to seven layers, and `docs/` holds the
user documentation in the four Diátaxis types. lds starts a new project,
shapes existing Markdown into the layers, makes pages from templates and
checks them.

lds is a CLI and one agent skill, `lds`, for Claude Code. The CLI does
the mechanics, and the skill does the judgment. Claude Code starts the
skill when you ask it to set up, write, shape or check a project's docs,
or to update them after a code change.

## Install

You need `curl` or Nix. The prebuilt binaries are for Linux amd64 and
macOS arm64.

Install the binary with the installer:

```sh
curl -fsSL https://github.com/procrastivity/lds/releases/latest/download/lds-install.sh | sh
```

Or install it with Nix:

```sh
nix profile add 'github:procrastivity/lds/stable'
```

To pin a release, follow `main`, build from source or use another
folder, see [Advanced install options](docs/guides/install-advanced.md).

Then install the skill:

```sh
lds install            # install the skill into each harness that lds finds
lds install <harness>  # install the skill into one harness
lds doctor             # report a stale or hand-edited skill
```

After each upgrade of the binary, run `lds install` again, so that the
skill matches it. `lds uninstall <harness>` removes exactly what
`lds install` wrote.

## Use it

Go to the root of your project, set it up, and check it:

```sh
lds init
lds check
```

Then ask Claude Code for the first page, for example "write the product
vision for this project". When the project already has Markdown docs,
ask it to shape them into the layers. The skill writes a shape manifest
that maps the old lines to pages, and stops. lds copies no line until you
review the manifest and commit it.

[Set up a new project](docs/getting-started/set-up-a-new-project.md)
gives the full steps.

## Project assets

A project can replace a template or a skill guide that lds ships with its
own copy in `.lds/assets/`. `lds asset export <path>` starts the copy,
and `lds asset <path>` shows which copy lds uses. See
[Project assets](docs/reference/project-assets.md).

## Develop

lds follows the [toolsmith contract](https://github.com/procrastivity/toolsmith)
(`toolsmith/v1`): it is a single static Go binary that installs itself
into agent harnesses as generated, version-stamped skills.

```sh
direnv allow      # or: nix develop
make check        # lint + test
make hooks        # pre-commit, both stages
```

[AGENTS.md](AGENTS.md) gives the rules for changes to this repository:
the gates, branches and pull requests, and the writing style.
[Releases](engineering/reference/releases.md) tells how a release
and the unstable track work.

## Documentation

- [User documentation](docs/README.md): start with
  [Set up a new project](docs/getting-started/set-up-a-new-project.md).
- [Design of record](engineering/README.md): lds documents itself with
  LDS. The decisions are ADRs in
  [`engineering/decisions/`](engineering/decisions/), and the product
  vision is [`engineering/product/vision.md`](engineering/product/vision.md).
