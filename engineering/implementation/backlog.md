# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## Template-update follow-ups

Updates to raw exported override assets and guides remain deferred.
Plan that surface separately before implementation.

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

## Check the other/ index and links

`lds check` does not report an `other/` folder that has pages and no
README. It does not report a track README that does not link a populated
`other/` folder. Add these two checks, as advisory findings.

## Limit the other/ index

An `other/` folder can hold hundreds of handoff notes, and its README
lists each one. Shorten a long index, for example with one line for each
subfolder. The evaluation runs show how large the folders grow.

## Follow a changed survey entry

`lds shape scan` writes the whole-file entry of a `move-other` file once.
The survey state can change later. The user can change the `track` of the
file, or the source can grow, so that the `lines: 1-N` of the entry goes
stale. Then the entry keeps its old target and range, and the scan does not
change them. Decide how the scan finds such an entry, for example with the
`reason` that it writes. Then it updates the entry or reports the
difference.

## Tell a reshaped page from a page that extract never wrote

`lds shape close` cannot tell a reshaped page from a page that extract
never wrote. Both are `changed`, and close accepts both. A hand-written page
at an entry's target can then hide a source that no page ever received.
Find a way to tell the two cases. For example, record the hash that
extract wrote. Then make close refuse the second case.

## Shorten a long former-ID table

The former-ID table has one row for each alias. A project with many
aliases gets the advisory finding `size.table` from `lds check` on
`engineering/reference/former-ids.md`. Choose a way to keep the page short,
for example one table for each source file.

## A verb to set a survey disposition

The setup mode tells the agent to edit `disposition`, `track` and `note` in
`.lds/survey/manifest.yaml` by hand. A verb, such as
`lds survey set <path> <disposition>`, would check the values and keep the
file format. Decide after the evaluation runs show whether hand edits fail.

## Keep the root README at shape close

The setup mode sets the root README to `stay`, and the agent writes its
layer facts into the first pages by hand. Let `shape` on the root README
keep the file at `lds shape close`. Then the facts can move verbatim.
The agent trims the file and does not delete it.

## Quiet the init and check findings for decided files

While `.lds/survey/manifest.yaml` exists and parses, `scaffold.Strays`
should leave out each file whose entry has a disposition. It should count
a folder by its undecided files only. The same item covers the
`index.page-unlinked` errors that `lds check` reports on `shape` and
`move-other` sources while a shape route is open.

The hand link that the guide asks for, for a `stay` file in the user
root, makes `docs/README.md` differ from its manifest hash. Then `lds check`
gives `index.readme-drift`, and a later `lds new` user page does not index
into that README. For example, the track README index could list the
`stay` files in the root.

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
