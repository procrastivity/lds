# Backport notes — `lds`

Fixes that flow from toolsmith into `lds`. This is the outbound
counterpart of `feedback.md`. Each item names its clause or decision, so
a session can pick one up alone. Each item starts with a `Status:` line,
as toolsmith's T49 asks.

---

**1. Use `prev.stdenv.hostPlatform.system` in `overlays.default` (C1.6, T35).**
Status: open

Toolsmith PR #40 (merge `b545b0b`, 2026-12-18) changed the overlay to read
`self.packages.${prev.stdenv.hostPlatform.system}.default`. On nixpkgs
26.05, each evaluation of the old name `prev.system` shows a warning. The
new attribute also exists on the nixos-25.05 channel, so the change is
safe on both channels.
In lds, the old line is in `flake.nix` (line 89) and
`contrib/binary-flake.nix.in` (line 54).

**2. Export the Home Manager module (C4.1, ADR-0022).**
Status: open

Toolsmith ADR-0022 (PR #41, merge `a0b1957`) and PR #42 (merge
`5b15277`), both 2026-12-18, make the skeleton flakes export
`homeModules.default`, a Home Manager module. The module adds the package
to `home.packages` and runs `lds install` after `writeBoundary`, so a
Home Manager rollback also rolls back the skills. Its options are under
`programs.lds`: `enable`, `package`, `harnesses` and
`failOnInstallError`. Two adoptions already ship the same module.

To adopt it, with the paths of the toolsmith repository on the left:

1. Copy the block between `# BEGIN home-module` and `# END home-module`
   from `assets/_skeleton/flake.nix` into `flake.nix` and
   `contrib/binary-flake.nix.in`, after `overlays.default`. Replace
   `toolname` with `lds`.
2. Copy `assets/_skeleton/scripts/home_module_test.go` into `scripts/`.
   It keeps the two blocks equal.
3. Add the "Home Manager" section of `assets/_skeleton/docs/install.md`
   to `docs/guides/install-advanced.md`.
4. Run `make check` and `nix flake check`.

**3. Port the release tag guards (`playbook/release-and-hygiene.md`).**
Status: open

The toolsmith skeleton's `contrib/release` has two guards that this
repository's copy does not have:

- `--major`, `--minor` and `--patch` refuse when no release tag exists.
  The first release must use the explicit form, `contrib/release v0.0.0`.
- The bump flags refuse a latest release tag that is not `vX.Y.Z`.

The playbook lists the first guard in its backport audit list. Port both
guards and their tests from the skeleton's `scripts/release_test.go`.
Then change the "no tags" case in `scripts/release_version_test.go`,
because it expects `v0.0.1`.

Both guards matter less in lds now. lds has release tags up to `v0.0.9`,
so the first guard cannot fire. `contrib/release` finds the latest tag
with `--match 'v[0-9]*.[0-9]*.[0-9]*' --exclude 'v*[!0-9.]*'`, so a tag
that is not `vX.Y.Z` never counts. The port keeps lds in step with the
skeleton. This item moved here from the lds backlog on 2026-12-22.
