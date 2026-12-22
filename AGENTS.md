# Working on lds

This file is for agents and people who change this repository. The
[README](README.md) tells how to install lds and set up the shell. This
file gives the rules for the work.

## Read first

1. [`engineering/README.md`](engineering/README.md) and the ADRs in
   [`engineering/decisions/`](engineering/decisions/). ADR-0001 gives the
   split: the skill does judgment, and the CLI does mechanics.
2. [`engineering/product/vision.md`](engineering/product/vision.md) and
   [`engineering/architecture/skill-and-cli.md`](engineering/architecture/skill-and-cli.md).
3. The wip backlog (`wip plumbing backlog list`) for deferred work, and
   [`engineering/product/roadmap.md`](engineering/product/roadmap.md) for
   the order of work.

The plan files in `engineering/implementation/` (`*-plan.md`,
`toolsmith-reconcile.md`) record past pull requests. Do not edit them,
except to remove a name that the privacy rule below does not allow.

## Find the work

The work is in wip: the matters and the backlog. Each matter has a
workplan, and most matters start from a backlog entry. Start with
`wip plumbing next`, and follow the wip skill. When your harness has no
wip skill, run `wip install <harness>`. When `wip` is not on the
machine, ask the user. Do not keep a list of lds work in a file in this
repository. The notes in `.toolsmith/` are not lds work: they record the
fixes that pass between lds and toolsmith.

## Shell and tools

- Go and the lint tools are only in the Nix dev shell. Run every `go`,
  `make`, `golangci-lint` and `toolsmith` command in it, for example
  `nix develop --command make check`.
- Run `make hooks` once. Then commit in the dev shell too
  (`nix develop --command git commit …`), so that the pre-commit hooks
  find their tools.
- Commit messages are Conventional Commits, such as
  `feat(shape): …` or `docs: …`. A hook refuses other messages.
- When a dependency changes, run `nix develop --command make deps`.
  Commit `go.mod`, `go.sum` and the refreshed `vendorHash` in `flake.nix`.
  Do not commit `vendor/`. The `vendor-hash` hook refreshes the hash when
  a commit changes `go.mod` or `go.sum`. If it changes `flake.nix`, stage
  that file and commit again. CI's `nix build` checks the pinned hash.

## Code layout

- `internal/cli/root.go` registers the verbs. Each verb is one package
  under `internal/verbs/`, and its constructor ends in `surface.Annotate`.
- The binary embeds `assets/`: the templates, the skill guides
  (`assets/guide/`) and the skill projection
  (`assets/templates/skills/`).
- Exit codes: a `refusal.*` error gives 3, an `internal.*` error gives 4,
  a usage error gives 2, and other errors give 1.
- **When you change a template** under `assets/templates/`, copy its old
  bytes to `internal/templates/history/<old sha256>` first. Then add the
  new hash to `internal/templates/history.lock`. Never remove a line from
  that file. The tests fail until you do both. The skill projection
  under `assets/templates/skills/` is not in the history.

## Gates

All four must pass before you open a pull request:

1. `make check`: lint and tests.
2. `make docs-check`: `lds check` on this repository's own docs, a
   test that `lds init` reports "already current", and a test that the
   manifest records each README as it is. Other advisory findings, such
   as `size.list`, do not fail it.
3. `toolsmith check .`: no findings. When it reports a new contract
   minor, reconcile it first, in its own commit. Read
   `toolsmith doc playbook/reconcile.md` for the steps.
4. `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...`

## Branches and pull requests

- Work on a feature branch from `main`. Open one pull request into
  `main`. Never merge it, and never push `main`.
- The pull request description gives:
  - what each commit does
  - the output of the gates
  - a section "Choices made without the user", with each choice that
    no ADR, plan or wip backlog entry settles
  - the follow-ups
- When a wip backlog entry says "Decide whether", the user makes that
  decision. Ask before you build it.
- Add a wip backlog entry for each piece of work that you defer, with
  `wip plumbing backlog add`. Before you start the work of an entry,
  promote it into a matter with `wip plumbing backlog plan`. When the user
  declines an entry, or it no longer applies, run
  `wip plumbing backlog decline <entry-id> --reason "…"`.
- After you change the wip backlog or a matter, run
  `wip plumbing sync run`.
- Ask the user before an action outside this repository, such as a
  change to another repository, a tracker, or a release tag. A write to
  the wip backlog or the matters of this repository is not such an
  action.

## Docs

lds documents itself with LDS. When you change a page in `engineering/`
or `docs/`, follow the guides that lds gives its own users:

- `go run ./cmd/lds asset guide/create.md` to add a page. It holds the
  ADR test: most choices are not ADRs.
- `go run ./cmd/lds asset guide/shape.md` to sort existing Markdown into
  the layers.

Write the facts that you know. When a fact is missing, write a `TODO:`
stub, and do not invent it.

## Writing style

Write docs, guides, help text and pull request descriptions in the plain
register of Simplified Technical English:

- active voice and simple tenses
- one topic per sentence, near 20 words
- a vertical list for more than three parallel items
- no semicolons and no em-dash joins

When the `ste9` tool is on the machine, check the file with
`ste9 lint --mode register <file>`. Commit messages and code are exempt.

## Privacy

This repository is public. The user tests lds on private projects. Name only
these projects: lds, lds-old, lds-abandoned, toolsmith and wip. Write
"a test project" or "an adoption" for any other project, and leave out
its branches, commits, paths and content. When you are not sure that you
can name a project, ask the user.
