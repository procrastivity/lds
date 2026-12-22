<!-- Moved here from procrastivity/toolsmith `feedback/lds.md` (main at 6cbffd5) on 2026-12-14,
     so that each tool keeps its own toolsmith notes. Paths in code spans,
     such as evidence/ and DECISIONS.md, are paths in the toolsmith repository. -->

# Upstream feedback — `lds`

Gaps that the `lds` instantiation found in the contract, the skeleton,
the playbook and the checker. No item here is a ratified decision. An item that
changes the contract needs a DECISIONS.md entry first (README, "Evolving
the conventions"). An item that changes only the skeleton, the playbook
or the checker can land as an ordinary fix.

lds is a public, GitHub-hosted tool (`procrastivity/lds`). It gives a
project layered documentation: an `engineering/` track in up to seven
layers, and a `docs/` user track. The CLI does the mechanics (`init`,
`new`, `check`, `asset`), and one projected skill does the judgment. It
was made with `toolsmith new` v0.0.7 (commit `ad76e4d`) on 2026-12-09, in
place, in a clone that already had a LICENSE commit. A reconcile with
contract v1.7 followed the same day, and a reconcile with v1.8 on
2026-12-10.

The review record is
`engineering/implementation/toolsmith-reconcile.md`. Its evidence is
`evidence/2026-12-09-contract-v1.7.md` and
`evidence/2026-12-10-contract-v1.8.md`, all in the lds repository.

Each item names its clause or file, so a session can pick one up alone.

---

## Contract

**1. Allow a marker-file project root (C5.5).**
C5.5 says a tool "MUST NOT infer a root from cwd, Git metadata, or
environment". lds needs one. A documentation tool runs from anywhere
inside the project, like `git` does. `lds check` in CI or in an agent
session must not need `--project-root` on every call.

lds walks up
from cwd to the nearest ancestor that holds `.lds/`, and `--project-root`
overrides the walk (`internal/project/root.go`). lds records this as a
known deviation, with the disposition "owner decision" in its review
record. Proposed rule: "A tool MAY take the root from the nearest
ancestor that contains `.<tool>/`, and `--project-root` overrides it."
Points for the decision:
- the marker is a folder that the tool owns, not Git metadata or an
  environment variable;
- the refusal when no marker exists. lds uses `not-found.project-root`.
  an earlier tool's feedback also asks for the code family of C5.5's
  refusal, so one decision can settle both;
- whether the walk stops at a filesystem boundary or at the home folder.

This relaxes C5.5, so it needs a DECISIONS.md entry first.

## Skeleton and chassis

**2. A fresh skeleton is stale at birth (C3.10, T25).** A second witness:
an earlier tool reported it first. Under contract v1.7, a skeleton from `toolsmith new`
v0.0.7 still writes `ContractReconciledMinor: 2`. Its first
`toolsmith check` reports one finding:

```
C3.10: manifest --json reconciliation is stale at v1.2; current minor is v1.7
```

The review range for a new tool is now v1.2 → v1.7: five history rows,
including the C4 runtime evidence that v1.7 asks for. In lds, that range
cost more work than the rest of the instantiation.

**3. The `new` checklist misses the bare `TODO:` markers.** Step 1 of
the checklist (`internal/verbs/new/new.go:223`) says
`grep -rn 'TODO(<tool>)'`. Two skeleton markers use a bare `TODO:`, so
that grep does not find them:
- `assets/_skeleton/internal/cli/root.go:26`, the root `Short`;
- `assets/_skeleton/flake.nix:61`, the flake `meta.description`.

The checklist names the root `Short` in its list, but its grep misses it.
Fix: change both markers to `TODO(toolname)`, or change the grep to
`grep -rn 'TODO'`.

**4. `new` leaves `OWNER` in the README and `flake.nix`.** On the
GitHub path, `new` knows the module path
(`github.com/procrastivity/<name>` by default, or `--module`). It still
leaves `github:OWNER/<tool>` in four lines of
`assets/_skeleton/README.md` (12, 13, 17, 25) and in one comment in
`assets/_skeleton/flake.nix` (18). The checklist does not mention them.
Fix: substitute the owner from the module path, or add the lines to the
checklist. The `OWNER/${PROJECT}` fallback in
`contrib/publish-unstable` is for dry runs only, and it can stay.

**5. The skeleton's `shellcheck` hook scans `vendor/`.** Look at
`assets/_skeleton/.pre-commit-config.yaml`. The trailing-whitespace,
end-of-file and gofumpt hooks exclude `^vendor/`. The file's comment
says that `vendor/` is upstream's bytes verbatim.

The `shellcheck` hook
has no exclude. CI runs `pre-commit run --all-files`, so the hook fails
on the first dependency that ships shell scripts. In lds, that was
`golang.org/x/sys` (for a no-follow `openat`). lds added
`exclude: '^vendor/'` to the hook. Fix: add the same exclude in the
skeleton, and in toolsmith's own copy if it has the same gap.

## Checker

**6. `toolsmith check` without Go on PATH reports a misleading C3.1
finding.** When `go` is not on PATH, `manifestVerb`
(`internal/verbs/check/audit.go`) reports:

```
C3.1: cannot run the manifest verb (need go, go.mod, and cmd/<tool>)
```

The finding reads as a defect in the tool. The real cause is the
environment: in a skeleton tool, Go is only in the flake dev shell, so
`toolsmith check .` outside `nix develop` always gets this finding. Fix:
when `exec.LookPath("go")` fails, report an environment error that says
Go is not on PATH and suggests `nix develop`, not a C3.1 finding.

## Skeleton and chassis, found later

**7. The chassis does not build for windows.**
`internal/harness/operation.go:62` (and its skeleton copy) calls
`syscall.Flock` and uses `syscall.LOCK_EX`, `syscall.LOCK_NB` and
`syscall.EWOULDBLOCK`. These do not exist for `GOOS=windows`, so
`GOOS=windows go build ./...` fails in `internal/harness`, in toolsmith
and in every tool made from the skeleton. lds found it with a windows
cross-compile. The code at fault is chassis code, not lds code.

No contract clause and no skeleton CI target names windows, so this is
not a conformance gap. It is a trap for the first tool that adds a
windows target. Fix, one of these:
- move the lock into `operation_unix.go`, and give other systems a
  `LockFileEx` version (`golang.org/x/sys/windows`) or a refusal;
- or say in the skeleton README that the chassis builds for unix only.

**8. The skeleton marks the optional `install` argument as required.**
`internal/verbs/install/install.go` (and its skeleton copy) has
`Use: "install <harness>"` and `Args: cobra.MaximumNArgs(1)`. With no
argument, `install` installs into each harness that it detects. The
angle brackets mark the argument as required, both in `--help` and in
the `usage` field of the manifest (C3.8). lds changed its copy to
`install [harness]`. `uninstall` keeps `<harness>`, because with no
argument it only prints the harnesses and its usage. Fix the skeleton
the same way. Filed as procrastivity/toolsmith#45.
