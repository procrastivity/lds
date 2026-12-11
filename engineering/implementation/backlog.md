# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## Template-update follow-ups

The first version updates rendered pages with their recorded template
identity and variables. It does not switch template types, migrate
variable sets, or update raw exported override assets and guides.
Plan those surfaces separately before implementation.

Automatic three-way merging remains ADR-0002's stretch goal. Recovery
bundles retain its inputs. The following draft specifications record
accepted user policies and proposed engineering details:

- [Opt-in template merge](../specs/template-merge.md), BDS-332.
- [Recovery restore](../specs/recovery-restore.md), BDS-333.
- [Explicit bundle cleanup](../specs/recovery-cleanup.md), BDS-334.
- [Unreferenced base cleanup](../specs/base-cleanup.md), BDS-335.

Implementation remains deferred. [ADR-0008](../decisions/0008-restore-saved-recovery-states.md)
accepts the page-write boundary extension for saved-state restore.
Recovery formats and scope coordination need review before destructive
cleanup. No automatic deletion is authorized.

## Unstable version stamp

`contrib/publish-unstable` computes its stamp with
`git describe --tags --match 'v[0-9]*' --always`. Its comment says that
this stamp uses the same tag namespace as the Makefile's `VERSION`. The
Makefile now uses the strict match and the `--exclude` pair, and it falls
back to `dev` when no release tag exists.

Make the script use the same describe arguments and fallback as the
Makefile. Then a pre-release tag such as `v1.2.3-rc1` cannot become the
unstable stamp. Update `scripts/publish_unstable_test.go` to match.

## The `other/` folders

Build [ADR-0007](../decisions/0007-fallback-other-folders-in-both-tracks.md):

- `lds check` accepts `engineering/other/`. Today it reports
  `layout.unknown-folder`. It applies no layer or template rule to pages
  in either `other/` folder.
- A README index template for an `other/` folder. A new template needs
  its hash in `internal/templates/history.lock`.
- The track README links the `other/` folder when it has pages.
- `lds init` and `lds check` warn when the user track root holds
  Markdown outside the four type folders and `other/`, and name
  `lds survey` as the next step.

## Shape from the survey, and former IDs

Two changes to the [shape route](../specs/shape-route.md):

- `lds shape scan` with no paths reads the survey state. It scans the
  `shape` and `move-other` files, and writes a whole-file entry into
  `other/` for each `move-other` file.
- The optional `aliases` field of an entry. `lds shape extract` writes
  `engineering/reference/former-ids.md` from it.

## The setup mode and the skill router

Write `assets/guide/setup.md`, and change the router in
`assets/templates/skills/claude-code/judgment.md`:

- The router starts the skill on "set up docs" and "write docs", also
  when the project has no `.lds/`. It sends that request to the setup
  mode.
- The setup guide runs `lds survey`, sets the dispositions, and proposes
  the init choices, the dispositions and the first pages in one message.
  It runs `lds init` only after the user approves. Init fixes the config.
- The setup guide asks the user about authority outside the repository,
  about sensitive facts, and before it changes a file that cites a doc.
  It never copies facts from repository metadata, such as remotes and
  host names.

Also add these rules to `assets/guide/shape.md`:

- Work by section, not by file.
- Keep a long journal as one whole file.
- Fix the citations from code and config in the reshape commit.
- Trim the root README, and never delete it.
- Check the status line of a plan against the code.
- Remove tracker tags from headings.

Also add to `assets/guide/create.md`: commit `.lds/manifest.yaml` with the
page, and use `--template` for another template of the same layer.

## Evaluation runs on the test projects

After the setup mode exists, run a cold agent session on a copy of each
test project. The session gets only the projected skill and the prompt
"set up docs for this project".

- Copy the project into a scratch folder with its ignored tool state.
  Leave out agent worktrees, build output and Nix result links.
- Run the small project first, then two medium ones, then the large ones.
- Compare each run with the survey of the project. Record the findings
  without project names.

The results decide the status of ADR-0007.

## Decide whether: a normalize verb for former IDs

Decide whether, and in which release, a verb rewrites the citations of
former IDs in code and config, and then removes
`engineering/reference/former-ids.md`.

## Decide whether: a dry run on a dirty work tree

Decide whether the verbs that write files run as a dry run by default
when the git work tree has changes. Today the survey only warns.

## Decide whether: the source of a former ID

Decide whether an alias records the table or the repository that the ID
comes from. One test project cites the decision IDs of another
repository in its code comments, as provenance. Wait for the evaluation
runs before you decide.

## Decide whether: embed patterns for other languages

Decide whether `lds survey` finds the embed patterns of languages other
than Go. Today the citation search finds a plain-text path and the
`//go:embed` patterns of Go. A runtime asset that another language loads
by a pattern has no citation.

## Keep the comments of the survey state

`lds survey` rewrites `.lds/survey/manifest.yaml` with a YAML encoder.
A comment that a person writes in the file is lost on the next run.
Keep the comments, as `lds shape scan` does for the shape manifest.
