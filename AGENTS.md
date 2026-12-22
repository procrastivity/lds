# Working on lds

Rules for agents and people who change this repository. The
[README](README.md) tells how to install lds and set up the shell.

## Privacy

This repository is public, and git keeps every leak. The user tests lds on
private projects. Name only lds, lds-old, lds-abandoned, toolsmith and wip,
also in commits and pull requests. Write "a test project" or "an adoption"
for any other project, and leave out its branches, commits, paths and
content. When you are not sure, ask the user.

## What lds must stay

The accepted ADRs in [`engineering/decisions/`](engineering/decisions/) win
over every other document. Read the ones that your change touches. When the
code and an ADR disagree, ask the user which one to change. Do not edit an
accepted ADR before you read
[Change an accepted ADR](engineering/decisions/README.md#change-an-accepted-adr).

- The skill does judgment, and the CLI does mechanics (ADR-0001).
- Git is the review boundary. Do not add digests, typed confirmations or
  evidence records for the user to manage.
- lds never replaces the content of a page, except through the explicit
  verbs that an ADR allows (ADR-0002, ADR-0008).
- The skill text names no harness-specific feature (ADR-0005).

## Change the code

- Go and the lint tools are in the Nix dev shell. Run `go`, `make`,
  `toolsmith` and `git commit` through `nix develop --command …`. Run
  `make hooks` once per clone. Commits are Conventional Commits.
- `internal/cli/root.go` registers the verbs, one package each under
  `internal/verbs/`. The tests in `internal/cli/` run the built binary.
- Read and write project files through `internal/safefs`, which refuses
  symlinks. An error code sets the exit code (`internal/exitcode`).
- A citation such as `C2.1` is a clause of the toolsmith contract. Read it
  with `toolsmith doc CONTRACT.md`.
- When you change what a verb does or prints, update these in the same pull
  request:
  - its help text
  - the guides in `assets/guide/` and the skill in `assets/templates/skills/`
  - the pages in `docs/` and `engineering/` that describe it
- When you change a template in `assets/templates/`, first copy its old bytes
  to `internal/templates/history/<old sha256>`. For a changed or new
  template, add its hash to `internal/templates/history.lock`, and never
  remove a line. The skill projection in `skills/` is exempt.
- When a dependency changes, run `make deps`. Do not commit `vendor/`.

## Change the docs

- lds documents itself with LDS. Before you add or move a page, read
  `go run ./cmd/lds asset guide/create.md`. To sort existing Markdown, read
  `guide/shape.md` the same way.
- Do not invent a fact. Write a `TODO:` stub.
- The plans and reconcile records in `engineering/implementation/`
  (`*-plan.md`, `toolsmith-*.md`) are history. Edit them only to remove a
  private name.
- Write docs, guides, help text and pull requests in plain Simplified
  Technical English: active voice, simple tenses, sentences near 20 words, no
  semicolons, no em-dash joins. When `ste9` is on the machine, run
  `ste9 lint --mode register <file>`.

## Find and record work

All lds work is in wip, never in a file here. Start with
`wip plumbing next`, and follow the wip skill (`wip install <harness>` adds
it). When `wip` is not on the machine, ask the user.

- Promote a backlog entry into a matter before you start it. Add an entry for
  work that you defer. Run `wip plumbing sync run` after each change.
- When an entry says "Decide whether", ask the user before you build it.
- `.toolsmith/` is separate. It records fixes that pass between lds and
  toolsmith.

## Open a pull request

Work on a branch from `main`. Never merge the pull request, and never push
`main`. Ask the user before an action outside this repository, such as a
tracker, another repository or a release tag.

These gates must pass first:

1. `make check`
2. `make docs-check`. It runs `lds init` for real, so review any file that it
   writes. Advisory findings do not fail it.
3. `toolsmith check .`, which CI does not run. When it reports a new contract
   minor, reconcile that first, in its own commit
   (`toolsmith doc playbook/reconcile.md`).
4. `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...`

The description gives what each commit does, the output of the gates, the
follow-ups, and a section "Choices made without the user". That section
lists each choice that no ADR, plan or wip entry settles.
