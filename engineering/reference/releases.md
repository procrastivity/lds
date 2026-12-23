# Releases

**Date**: 2026-12-15

This page records how lds makes a release, the unstable track, the Nix
refs that install a build, and the release installer. The user guide
[Advanced install options](../../docs/guides/install-advanced.md) shows
these facts for readers.

## Cut a release

Pushing an annotated `vX.Y.Z` tag is the only human release action.
`contrib/release` does it:

1. It runs the local copy of the CI gate.
2. It writes the git-cliff release notes into the annotated tag message.
3. It pushes the tag, and watches the CI run with `gh`.
4. For a release from `main`, it then runs `contrib/promote-stable`.

The tag push starts `.github/workflows/release.yml`. The workflow runs
the gate again, cross-compiles, copies `scripts/install.sh` as
`lds-install.sh`, writes `SHA256SUMS` and makes the GitHub release.

The release notes are in the tag and in the release body. git-cliff
writes CHANGELOG.md for each release, and nobody commits it.

Version stamps come from the release tags. The Makefile runs this command,
which leaves out milestone and pre-release tags:

```sh
git describe --tags --match 'v[0-9]*.[0-9]*.[0-9]*' --exclude 'v*[!0-9.]*' --dirty
```

A Nix build from source stamps the commit, because a flake cannot see
tags.

`contrib/release` takes one of `--major`, `--minor`, `--patch` or a
`vX.Y.Z` tag. These flags change what it does:

| Flag | Effect |
| --- | --- |
| `--no-watch` | Do not watch the CI run. A release then waits for the published binaries, and an unstable run only starts. |
| `--unstable` | Start the unstable workflow for `main` on `origin`. It makes no tag and no release. |
| `--force-unstable` | As `--unstable`, but build also when `unstable` already has that commit. |
| `--keep <N>` | Only after `--unstable` or `--force-unstable`: keep the newest N unstable builds. The default is 10. |

## Nix refs

| Ref | Made by | What it installs |
| --- | --- | --- |
| `stable` | `contrib/promote-stable` | The binaries of the latest release |
| `bin-vX.Y.Z` | `contrib/promote-stable` | The binaries of one release |
| `unstable` | `contrib/publish-unstable` | The binaries of the newest unstable build |
| `vX.Y.Z` | the release tag | A build from source |
| `main` | | A build from source |

`stable`, `bin-vX.Y.Z` and `unstable` each hold a generated flake,
rendered from `contrib/binary-flake.nix.in`. The flake fetches the
prebuilt binaries for `x86_64-linux` and `aarch64-darwin`, and pins
their hashes, so Nix compiles nothing. Other systems get no package from
these refs. `promote-stable` moves `stable` only by a fast-forward, and
`--tag-only` writes only the `bin-vX.Y.Z` tag.

Each ref gives a profile entry named `lds`, so `nix profile upgrade lds`
works. A check on 2026-12-15 showed this for `stable`, `unstable` and
`bin-v0.0.5`.

## The unstable track

`.github/workflows/unstable.yml` runs `contrib/publish-unstable` each day
at 05:17 UTC, after each release, or by hand on `main`. The script stops
when `unstable` already records the head of `main`. Otherwise it builds
`main`, publishes the binaries as a prerelease named
`unstable-<UTC yyyymmddHHMM>-<sha7>`, and moves `unstable` to a generated
flake.

An unstable build is not a release. It has no `v` tag and no changelog,
and its prerelease is never the latest release. The script then deletes
the unstable prereleases beyond the newest 10 (`LDS_UNSTABLE_KEEP`).

## The release installer

The release workflow publishes `scripts/install.sh` with each release as
`lds-install.sh`.
It does these steps:

1. It picks the binary for the platform: `lds-linux-amd64` or
   `lds-darwin-arm64`. It refuses other platforms, Windows too.
2. It downloads the binary and `SHA256SUMS` from the latest release, or
   from the release that `LDS_VERSION` names.
3. It checks the binary against `SHA256SUMS`, with `sha256sum` or
   `shasum`.
4. It copies the binary to a temporary file in the install folder, then
   moves the file into place.
5. It prints the version, a note when the folder is not on `PATH`, and
   the next step.

| Variable | Default | Effect |
| --- | --- | --- |
| `LDS_VERSION` | empty: the latest release | The release tag to install. It must match `vX.Y.Z`. |
| `LDS_INSTALL_DIR` | `$HOME/.local/bin` | The install folder. A relative path starts from the current folder. |
| `LDS_BASE_URL` | `https://github.com/procrastivity/lds` | The base of the release URLs. |

The URL of the latest release is `<base>/releases/latest/download/`. The
URL of a pinned release is `<base>/releases/download/<tag>/`.

The installer has no unstable track. GitHub never marks a prerelease as
the latest release, so the installer stays on the released builds.

The tests are in `scripts/release_install_test.go`.

## Related Documents

- [Advanced install options](../../docs/guides/install-advanced.md)
- [Set up a new project](../../docs/getting-started/set-up-a-new-project.md)
