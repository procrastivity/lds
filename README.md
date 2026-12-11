# lds

lds gives a project documentation in two tracks: `engineering/`, the
design of record in up to seven layers, and `docs/`, user documentation
in the four Diátaxis types. It helps a project get there, by starting
fresh or by shaping its existing docs into the layers, and stay there, by
creating pages from the selected templates and checking them. It is for
maintainers and the agents that work with them: the CLI does the
mechanics, and the projected skill does the judgment.

Built on the [toolsmith contract](https://github.com/procrastivity/toolsmith)
(`toolsmith/v1` — the manifest declares it): a single static Go binary
that projects itself into agent harnesses as generated, stamped skills.

## Install

```
curl -fsSL https://github.com/procrastivity/lds/releases/latest/download/lds-install.sh | sh
nix profile install github:procrastivity/lds/stable   # alternative: the same binary, through Nix
```

`stable` names the latest release. To pin one release, use its
`bin-vX.Y.Z` tag: `nix profile install github:procrastivity/lds/bin-v1.2.3`.
Both hold a generated flake that installs the release's prebuilt binary
(Linux amd64, macOS arm64), so Nix compiles nothing.
`contrib/promote-stable` writes them after each release. The `vX.Y.Z`
tags and `main` build from source.

To follow `main` between releases, install the newest unstable build (a
prebuilt binary, not a release):
`nix profile install 'github:procrastivity/lds?ref=unstable'`. Only the
newest 10 unstable builds stay downloadable, so pin `stable` or a
`bin-vX.Y.Z` tag when a pin must last.

The installer puts the `lds` binary in `~/.local/bin` by default.
Installing the binary is separate from projecting its skills into a
harness; once the binary is on `PATH`, run:

```
lds install                            # project into every detected harness
```

`lds install <harness>` targets one harness; `lds uninstall
<harness>` removes exactly what install wrote; `lds doctor` reports
stale or drifted projections.

## Optional project-local runtime assets

The root command accepts `--project-root PATH`, but that context does not
make every verb read project files. Only a named runtime reader that opts
in uses it, for known shipped names under
`<root>/.<tool>/assets/<name>`; a missing file falls through to the normal
asset chain, while invalid roots and unsafe or unreadable files refuse.
The project directory is caller-trusted, and the check is not a sandbox
against concurrent writers. Keep config, `Tree`, manifest, install,
doctor, stamps, and embedded `CONTRACT.md` on their existing paths. See
C5.5 in the toolsmith contract.

For a command whose runtime reader opts in, select the root explicitly:

```sh
lds --project-root /work/acme <runtime-command>
```

The generated chassis has no project-aware runtime reader by default; the
placeholder command must be implemented to call `asset.ResolveIn`.

## Develop

```
direnv allow      # or: nix develop
make check        # lint + test
make hooks        # pre-commit, both stages
```

Version stamps come from release tags (`git describe --match 'v[0-9]*'`);
pushing an annotated `vX.Y.Z` tag is the only human release action.
CHANGELOG.md is generated per release, never committed.

[AGENTS.md](AGENTS.md) gives the rules for changes to this repository:
the gates, branches and pull requests, and the writing style.

## Design of record

The design of record lives in [`engineering/`](engineering/), and lds
documents itself with LDS. Decisions are ADRs in `engineering/decisions/`;
the product vision is `engineering/product/vision.md`.
