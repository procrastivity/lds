# Advanced install options

**Date**: 2026-12-15

## Goal

Install lds in a way that the usual install does not cover: one pinned
release, the newest unstable build, a build from source, or a different
folder. At the end, `lds` runs and its skill is current.

## Prerequisites

- `curl` and `sh` for the release installer, or Nix for the flake.
- For a prebuilt binary: Linux amd64 or macOS arm64. On other platforms,
  build from source with Nix or Go.
- The usual install is in the [README](../../README.md#install) and in
  step 1 of [Set up a new project](../getting-started/set-up-a-new-project.md).

## Steps

### Choose a track

| Track | What you get | Release installer | Nix ref |
| --- | --- | --- | --- |
| Latest release | The newest release, prebuilt | The default | `stable` |
| One release | One release that does not change, prebuilt | `LDS_VERSION=vX.Y.Z` | `bin-vX.Y.Z` |
| Unstable | The newest build of `main`, prebuilt. It is not a release. | Not available | `unstable` |
| Source | One release, built from source on your machine | Not available | `vX.Y.Z` |

The installer has no unstable track, because an unstable build is not a
release. A daily job builds `main` and publishes it as a prerelease when
`main` changed. Only the newest 10 unstable builds stay downloadable.

### Install one release with the installer

Set `LDS_VERSION` on `sh`, not on `curl`:

```sh
curl -fsSL https://github.com/procrastivity/lds/releases/latest/download/lds-install.sh | LDS_VERSION=vX.Y.Z sh
```

The value must be a release tag in the form `vX.Y.Z`, such as `v0.0.5`.
To pin the installer script too, download it from the release:

```sh
curl -fsSL https://github.com/procrastivity/lds/releases/download/vX.Y.Z/lds-install.sh | LDS_VERSION=vX.Y.Z sh
```

### Install to a different folder

The installer puts `lds` in `~/.local/bin`. To use a different folder,
set `LDS_INSTALL_DIR`:

```sh
curl -fsSL https://github.com/procrastivity/lds/releases/latest/download/lds-install.sh | LDS_INSTALL_DIR=/opt/bin sh
```

The installer makes the folder when it does not exist. A relative path
starts from the current folder. The folder must be on your `PATH`. When
it is not, the installer prints a note.

### Install a track with Nix

Use one of these lines:

```sh
nix profile add 'github:procrastivity/lds/stable'       # the latest release
nix profile add 'github:procrastivity/lds/bin-vX.Y.Z'   # one release
nix profile add 'github:procrastivity/lds/unstable'     # the newest unstable build
nix profile add 'github:procrastivity/lds/vX.Y.Z'       # one release, built from source
```

`stable`, `bin-vX.Y.Z` and `unstable` install a prebuilt binary, so Nix
compiles nothing. They have a package only for Linux amd64 and macOS
arm64. On other platforms, use a `vX.Y.Z` tag, which builds from
source.

### Upgrade or change the track with Nix

To upgrade, run:

```sh
nix profile upgrade lds
```

An upgrade follows `stable` and `unstable`. A tag does not move, so an
upgrade of a `bin-vX.Y.Z` or `vX.Y.Z` entry changes nothing.

To change the track, remove the entry, then add the new ref:

```sh
nix profile remove lds
nix profile add 'github:procrastivity/lds/unstable'
```

### Build from a checkout

In a checkout of the lds repository, run:

```sh
nix develop --command make build
```

The binary is `bin/lds`. Copy it to a folder on your `PATH`.

### Install the skill again

After each install or upgrade of the binary, run:

```sh
lds install
```

## Result

Run these commands:

```sh
lds version
lds doctor
```

`lds version` prints the version that you chose. `lds doctor` reports
the skill as `current` and prints `no issues found`.

## Troubleshooting

### Nix cannot download a pinned unstable build

Only the newest 10 unstable builds stay downloadable. Each unstable
publish deletes the older ones, and a flake that points to one stops working. Install from
`unstable` again, or pin `stable` or a `bin-vX.Y.Z` tag when the pin
must last.

### The installer does not support your platform

The installer stops with one of these messages:

- `unsupported Linux architecture`
- `unsupported macOS architecture`
- `Windows is not supported by this installer`
- `unsupported platform`, on any other system

The installer has binaries only for Linux amd64 and macOS arm64. On
another platform, install a `vX.Y.Z` tag with Nix, or build from a
checkout.

### Nix has no `nix profile add` command

Older Nix versions call the command `nix profile install`. Use it with
the same ref. Newer versions keep `install` as an alias of `add`.
