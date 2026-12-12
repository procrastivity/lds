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
file format. The evaluation runs showed one failure of hand edits: a note with an
unquoted colon broke the YAML. The guide now says to quote it. Decide
whether to add a verb.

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

## Evaluation runs on the large test projects

The evaluation runs on a small test project and two medium ones are
done. They gave the guide fixes, four CLI fixes and the status of
ADR-0007. Run a cold agent session on a copy of each large test project,
against the fixed guides and the fixed CLI. The session gets only the
projected skill and the prompt "set up docs for this project".

- Copy the project into a scratch folder with its ignored tool state.
  Leave out agent worktrees, build output and Nix result links.
- Compare each run with the survey of the project. Record the findings
  without project names.
- Check the rules of ADR-0007 on a large `other/` folder, and the size of
  its index (see "Limit the other/ index").
- Check that the base-name and folder citations of the survey give few
  false positives on a large tree.

## Render the stay files of the user root into the README

A `stay` file in the user track root needs a link from the track README.
The guide asks for a hand link, and that link puts the generated README
into permanent drift. Each later `lds new` user page keeps the README and
asks for a hand link. `lds check` also keeps advising `lds survey` for the
file. Render the `stay` files of the user root into the generated README
from the survey state, as a template variable, as for `other/`. Make
`lds check` skip `layout.user-unsorted` for a file whose disposition is
`stay`.

## Rewrite the anchors when extract splits a file

In-file anchors, `(#anchor)`, become dead anchors in another page when the
heading goes to another entry. A link to `<source>#<anchor>` breaks at
close. `lds shape extract` knows which entry holds each source heading.
Rewrite such links to `page.md#anchor`, or warn for each one. Or write a
map from source ranges to pages that `lds shape close` keeps, so that a
lint can resolve former step and section numbers.

## Drop a source in one step

To drop a source after a scan, the guide asks for two steps: set the survey
disposition to `stay` or `ignore`, then run `lds shape scan --remove`. A
plain `lds shape scan` adds the source again while the disposition is
`shape`. Choose one verb or one flag that does both.

## Skip the lds-page sources in the shape scan

A file that is already in a layer folder or a type folder becomes an
`lds-page` after `lds init`. `lds shape scan` still takes it as a source
when its disposition is `shape`. Make the scan refuse, or skip, a source
of the kind `lds-page`, and say why.

## Reuse the header of a split table

A range that starts inside a Markdown table loses the header row, and the
rows then render as text. `lds check` does not see it. Let an entry reuse a
header range, for example with a `header:` field that repeats the lines.
Add a `lds check` finding for a table separator row that a blank line and
more pipe rows follow.

## An advisory for a page with no H1

A layer page that starts at an H2 and has no H1 passes `lds check`. Add an
advisory finding, such as `title.missing`.

## Keep the README index labels current

The labels of a decision or layer README index freeze at extract time.
After the reshape adds the H1 headings, the index still shows file names.
`lds init` says "already current", and `lds check` is silent. Render the
labels from the current H1, or have `lds check` report the drift.

## Remove the empty folders at close

`lds shape close` deletes the sources and keeps their folders, also when a
folder is then empty. Remove each empty parent folder.

## Default an embed-only citation to stay

A single `//go:embed` line cites dozens of assets, and each one waits for a
disposition. Suggest `stay` for a file that only an embed directive cites,
or group these files in the output.

## Warn when only some entries of a source have aliases

In one run the agent gave aliases to the ADR entries of a decision log.
It left out the other entries of the same log, and code still cites their IDs. Let
`lds shape validate` warn when some entries of a source have aliases and
others with the same heading pattern have none.

## Check the paths in code spans

`lds shape close` lists each mention of a deleted source path, but only at
close. A later `lds check` cannot tell a stale path from another path.
Add an advisory finding, such as `link.stale-path`, for a code-span path
in a page that does not exist in the project.

## Wrap an ADR target at extract

An entry for a decisions target gets bare source lines, so `lds check`
reports the ADR status until the reshape. Let `lds shape extract` wrap such
a page in the ADR template, with the date from the entry text or a
`TODO:`.

## Report an untrimmed README

A run can stop after part of the README facts are in pages and before the
trim. The README and the pages then hold the same facts twice. Have
`lds survey` or `lds check` report the README as "facts not yet in pages"
until the agent trims it.

## Print the survey next step after approval

After the dispositions, `lds survey` prints "next: run lds init". That
comes before the user approves the proposal. Print "send the proposal",
and then "after approval, run lds init".

## Count the stem of a base name in the survey

The survey counts only a base name with its extension, such as
`DECISIONS.md`. Code often says "DECISIONS D12" or "DECISIONS §5.3" with
no extension. The user decided that a stem counts when all of these are
true:

- The stem is in upper case and has six letters or more. It matches the
  stem of exactly one Markdown file, with the same case.
- A hint is next to the stem on the same line, before it or after it:
  - a section mark and a number, such as `§5.3`, `§ 5` or `¶4`
  - an ID, such as `D12` or `ADR-3`
  - a section word and a number, such as "section 4", "entry 7" or
    "step 3"
  - a lead word just before the stem: "see", "per", "from", "under" or
    "according to"

"in" is not a lead word, because "in UPDATE mode" would match. A stem with
no hint, such as "(DECISIONS)", does not count. A test file does not cite
by stem.

## Make the survey folder match faster

The folder citations make `lds survey` slower on a large tree. A tree
with 6000 code files and 1000 docs takes about 1.7 s, and the old survey
took 0.2 s. The time goes to the folder match on each line that holds a
`/`. Make the seen-maps in `candidates` only on the first match. Test the
first segment of each folder before the full search.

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
