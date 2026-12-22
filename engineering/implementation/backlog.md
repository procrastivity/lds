# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges.

## Template-update follow-ups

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
unquoted colon broke the YAML. The guide now says to quote it.

Another run set 121 of its 178 dispositions with a script, because they followed a
path pattern. A later run on lds itself set all 96 of its dispositions to
`stay` with a script. A verb that takes a glob would cover that case. Decide
whether to add a verb.

## Keep the root README at shape close

The setup mode sets the root README to `stay`, and the agent writes its
layer facts into the first pages by hand. Let `shape` on the root README
keep the file at `lds shape close`. Then the facts can move verbatim.
The agent trims the file and does not delete it.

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
- Count the ADRs against the rows of each decision log. On a test
  project, a log of 29 rows gave 29 ADRs before the stricter ADR test.
  About half of those rows fail the test. Check that a cold run now sends
  the failed rows to their subject pages.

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

## An advisory for a page with no H1

A layer page that starts at an H2 and has no H1 passes `lds check`. Add an
advisory finding, such as `title.missing`.

## Remove the empty folders at close

`lds shape close` deletes the sources and keeps their folders, also when a
folder is then empty. Remove each empty parent folder.

## Default an embed-only citation to stay

A single `//go:embed` line cites dozens of assets, and each one waits for a
disposition. Suggest `stay` for a file that only an embed directive cites,
or group these files in the output.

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

## Make the survey folder match faster

The folder citations make `lds survey` slower on a large tree. A tree
with 6000 code files and 1000 docs takes about 1.7 s, and the old survey
took 0.2 s. The time goes to the folder match on each line that holds a
`/`. Make the seen-maps in `candidates` only on the first match. Test the
first segment of each folder before the full search.

A page that lds manages also cites a file by path and by link. The scan
of these pages costs lines times targets for each page. The survey builds
the needles once for each folder, and this helped little. A synthetic tree
of 400 pages and 2000 notes took about 1.1 s, against about 55 ms before
the change. The run on this repository went from about 61 ms to 75 ms.
Index the targets, so that a line does not test every needle.

## A guide for the drift mode

Nothing in lds finds a topic that the docs leave out:

- `lds survey` sorts only the Markdown files that exist.
- `lds check` has no coverage check.
- The setup guide proposes at most five lines of first pages, one time.
- The create guide writes only the pages that the user asks for.

The [skill and CLI](../architecture/skill-and-cli.md) page names a drift
mode, but it has no guide. Write `guide/drift.md`, and let the skill load
it when the user asks for an audit of the docs. The guide compares the code
surface, such as the commands and the config keys, with the reference and
user pages. It proposes each missing page, and it reports each page that
conflicts with a higher page. The user approves the proposal before the
agent writes a page.

## Share the content-subfolder rule between scaffold and check

`scaffold.HasContentSubfolder` decides when `lds init` lists a type README.
The `listDir` classifier in `checkIndex`
(`internal/verbs/check/structure.go`) decides which subfolder counts as
content. The two must agree on which subfolder is content. Today only a
comment keeps them in step. Make `checkIndex` call one shared rule.

## A user guide for a project that has docs

The tutorial
[Set up a new project](../../docs/getting-started/set-up-a-new-project.md)
is for a project with no docs. Two of its parts skip the survey:

- Step 7 gives step 3, `lds init`, to the agent with the request "Set up
  lds in this project". The setup mode runs `lds survey` first, and it
  sends a proposal before `lds init`.
- "Next steps" sends a project with Markdown docs to `lds shape`.

No user page tells how to set up docs in a project that has Markdown
files. Add a guide in `docs/guides/` for the mixed route: the survey, the
proposal, init, the shape route and the first pages. Then fix the two
parts of the tutorial and link them to the guide.

## Leave fixtures out of the base-name count

Markdown in a fixture folder still counts in `distinctBase` and
`stemTargets`. A fixture with the same name as a real doc makes the base
name of the doc not distinctive. Then the base-name and stem citations of
the doc stop. Leave the fixture files out of both counts.

## Decide whether: a new survey kind bumps the state version

An older lds binary refuses a survey state that holds the kind `fixture`
with `refusal.survey-invalid`. Its message tells the user to fix the line by
hand. The state version stays 1. Decide whether a new kind bumps the state
version, or whether the message points the user to an upgrade.

## Find shortcut references and multi-line links

The survey and `lds check` share a line-based link parser. It misses a
shortcut reference, such as `[label]`, and a link that spans more than one
line. Neither the survey nor `lds check` sees these links.

## Adopt a README whose index labels froze

`lds init` renders an existing README with the current page titles as
labels. A README whose labels froze, for example at extract, equals no
such render. So init records it as hand-edited, and `lds new` keeps it
until `lds template update --force` replaces it. Init can also try a
render that takes each label from the README's own link to that page.
When that render matches, init records the README as clean, and
`lds check` reports `index.label-stale` with the plain update as the fix.

## Ignore .DS_Store in the empty type folder rule

The rule `layout.empty-type` counts every file other than the README as
content. macOS can add a `.DS_Store` file to a folder. Such a file stops
the finding, and it stops `lds check --fix` from removing the folder.
Make the rule ignore a known list of system files, such as `.DS_Store`
and `Thumbs.db`. `--fix` would then delete them with the folder.

## Decide whether: lds check reports an empty layer folder

`lds init` still creates a README in each used layer, also with no page.
A layer README explains what goes in the folder, unlike a type README.
These are the options:

- (a) No change.
- (b) An advisory, such as `layout.empty-layer`, with no fix.
- (c) An advisory whose fix sets the layer to `skip` and removes its
  README. `init` writes `.lds/config.yaml` only on the first run, so this
  fix would be the first verb to change the config.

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

## Report fewer false orphan rows

`content.split-table` (`OrphanRows` in `internal/markdown/blocks.go`)
reports some rows that are not orphans:

- `Tables()` undercounts a table that has a lazy non-pipe line in its
  body. The check reports the pipe rows after that line.
- `htmlComments` marks a whole line as comment when a comment opens and
  closes on it. A row such as `| 2 <!-- x --> |` then splits an orphan
  run, and the check reports the run twice.

Make `Tables()` agree with GFM, and mask only the comment span.

## Repeat a header before a later range

The `header:` field of a shape entry applies only before the first range
of the entry. A split table inside a later `from` item has no fix. Let
the field repeat a header before a later range.

## Echo validate advisories in extract

`lds shape extract` does not print advisory findings, such as
`shape.alias-partial`. An agent sees them only from `lds shape validate`.
Print the advisory findings in the output of `lds shape extract`.

## Give a file in a default folder no disposition before init

Before `.lds/config.yaml` exists, `lds survey` lists each file that
becomes an `lds-page` at init as `cited` or `doc`, with no disposition.
These are the files in layer, type and `other/` folders, and the
track-root READMEs. On lds, 53 of the 96 files that waited were of this
kind, and 12 of them were READMEs. Two of the 53 are track-root READMEs:
`docs/README.md` and `engineering/README.md`.

Step 3 of the setup guide fixes the answer for a file "already in a layer
or type folder": `stay`. The rule does not name the track-root README.
The work is mechanical.

Before init, let such a file need no disposition. For example, give it a
pending kind that becomes `lds-page` at init. Or let step 3 of the setup
guide say to leave these files with no disposition, and have the survey
accept it.

A new pending kind depends on the open item "Decide whether: a new survey
kind bumps the state version". Before init, the default roots are only a
guess, because the user can choose other roots at `lds init`.

## Give a disposition no effect on an lds-page

A file in a layer folder, a type folder or a track-root README can have
`disposition: stay`. At `lds init` it becomes an `lds-page`, but it keeps
the disposition. Each later edit of such a page gives "changed, with a
disposition" and the next step "check that the disposition of each changed
file still fits". The agent must remove `changed: true` by hand. An
`lds-page` with no disposition gives no step. Also, `lds shape scan` still
takes an `lds-page` as a source when its disposition is `shape`.

The user decided this on 2026-12-14: a disposition has no effect on an
`lds-page`. The work has two parts.

- `lds survey` sets no `changed` mark on a file of the kind `lds-page`,
  whatever its disposition. So it gives no check-changed step for it. The
  survey still never writes or removes a disposition, so the rules in
  `engineering/reference/survey.md` and `engineering/specs/survey.md` stay.
  Only the rule that the survey sets `changed: true` on a changed file with
  a disposition gets an exception for an `lds-page`. Update the spec and
  the reference with the code. The survey output can say that the
  disposition has no effect on an `lds-page`.
- `lds shape scan` skips a source of the kind `lds-page`, and says why.

The user did not choose two other options. One was a fix to step 3 of the
setup guide (`assets/guide/setup.md`). The other was a CLI that drops the
`stay` disposition when a file becomes an `lds-page`.

## Count a folder-less path in a test file as a base name

The survey rule says that a test file cites by neither base name, stem nor
folder. But a name with no folder in a test string, such as `README.md` or
`AGENTS.md`, matches as a path from the root. On lds, 21 `_test.go` files
name the root README this way, and `internal/verbs/survey/run_test.go`
cites `AGENTS.md`. Other test files name `docs/README.md` or
`engineering/README.md`, and these do not count. Step 2 of the setup guide
asks the agent to read the citing lines. So this is noise for any project
whose test files, in any language, write a root-named file.

In a test file, treat a path with no folder as a base name, as the survey
already does for pages.

One edge case remains. A test file in the root folder can really read a
root doc by its bare name. After the fix, it stops citing that doc. For a
root-folder file, the path from its own folder and the path from the root
are the same text.

## Set the rules for the README trim

Step 8 of the setup guide says: "Install and setup stay in it. Build,
release and config facts go to implementation or reference." The runs
showed three gaps:

- The step does not tell the agent to check a README fact against the code
  and `lds <verb> --help` before it moves the fact into a page. In one run,
  chassis text that is false for lds went from the README into a new
  reference page. The reference page is in the authority order, and the
  root README is not.
- A contributor "Develop" block is setup and build at once. Two runs kept
  it in the README and copied it into a page, so the facts are in two
  places.
- Install detail for users, such as version pins and the unstable channel,
  went to an implementation page. The implementation layer marks its pages
  as short-lived.

In step 8, say to check each fact against the code first. When the fact
conflicts with the code, write a `TODO:` and tell the user. Say that a fact
lives in one place: the README keeps it, or a page keeps it and the README
links to it. Say that install detail stays in the README or goes to a user
page, and that implementation takes only contributor build and release
steps.

## Add an implementation plan template and a rule on template sections

`lds new implementation` has only the template `implementation-tech-stack`.
A build page, a plan or a reconcile note starts from tech-stack sections
that do not fit. In one run, the agent deleted every section. The create
guide does not say whether an agent may remove a template section that does
not apply.

The user decided this on 2026-12-14. The work has two parts.

- The create guide (`assets/guide/create.md`) says that the sections of a
  template are guidance. An agent removes a section that does not apply.
  It keeps the parts that `lds check` reads, such as the status of an ADR.
  This holds for every layer.
- Add a template `implementation-plan`. Select it with
  `lds new implementation --template implementation-plan`. Its sections
  follow the plan pages of this repository: context, settled choices,
  steps, and when the work is done. The template `implementation-tech-stack`
  stays the default.

The work touches the new template under `assets/templates/`, the catalog in
`internal/templates/catalog.go` (the layer options and the pages list), and
its tests. A new template needs no history entry, because only a changed
template does.

## Trim an empty stay-link block in the user README

`lds init` renders `docs/README.md`. When no file in the user root has
the disposition `stay`, the README holds two extra blank lines before the
closing paragraph. Trim the block when it renders empty.

## Commit the pages before the final survey

Step 8 of the setup guide says to follow `lds asset guide/create.md`.
Step 10 of that guide already says "Commit every file that `lds new`
changes". But steps 8 and 9 of the setup guide do not repeat it. Nothing
says to commit the README trim before the survey.

The survey lists files with `git ls-files`. So a survey on a dirty work tree warns, records
`dirty: true`, and does not see untracked pages unless you give
`--untracked`. Say in the setup guide to commit the pages and the trim
first.

## Report a thin ADR

The ADR test says that a thin ADR is a sign that the choice fails. An
example is an ADR whose decision fits in one line, with no rejected
option. Only the agent sees the sign today. Have `lds check` give an
advisory for an ADR with an empty Decision section, or with only a
`TODO:` stub under Consequences after the reshape. The check reads the
sections of the configured ADR template.

## Backport the release tag guards

The toolsmith skeleton's `contrib/release` has two guards that this
repository's copy does not have:

- `--major`, `--minor` and `--patch` refuse when no release tag exists.
  The first release must use the explicit form, `contrib/release v0.0.0`.
- The bump flags refuse a latest release tag that is not `vX.Y.Z`.

The toolsmith playbook `playbook/release-and-hygiene.md` lists the first
guard in its backport audit list. Port both guards and their tests from
the skeleton's `scripts/release_test.go`. Then change the "no tags" case
in `scripts/release_version_test.go`, because it expects `v0.0.1`.

## Use the new Nix forms in the release scripts

The README and the user pages now use `nix profile add` and the GitHub
path form, such as `github:procrastivity/lds/unstable`. Nix 2.35 calls
`nix profile install` a deprecated alias of `add`. The release scripts
still print the old forms:

- `contrib/promote-stable` prints `nix profile install` in the generated
  README and in its last message.
- `contrib/publish-unstable` prints
  `nix profile install 'github:${REPO_PATH}?ref=${BRANCH}'` in the
  prerelease notes and in the generated README.

Change both to `nix profile add` and the path form
`github:${REPO_PATH}/${BRANCH}`. On 2026-12-15, no test read this hint
text. The toolsmith backlog entry 01M9XND7PNFRVBZ2W9TAGTGJZ4 makes the same
change to the skeleton's `publish-unstable`. Compare with it before the
port.

## Say where images and brand files go

No lds guide tells an agent where a project keeps its images, logos and
brand files. The tools already accept images:

- `lds check` does not report an image under `docs/` as a stray.
- `lds survey` counts a folder with images in it as a docs folder.
- `lds shape extract` rewrites the relative image links of a page that it
  moves.

Add a short section to `assets/guide/create.md` or
`assets/guide/shape.md` with these rules:

- Keep logo and brand source files in a top-level `art/` folder, outside
  the layers. A page links to the file in `art/` and does not copy it.
- Put an image that a docs page shows in `docs/images/`. Decide whether
  an image can also go next to its page.
- Put a logo above the H1 of a README, on its own line, as an HTML `img`
  with a `width`. Do not put the logo in the H1. The index title is the
  text of the first H1 (`TitleOf` in `internal/scaffold/pages.go`), so the
  H1 must stay plain text.

An adoption tried the logo shape on 2026-12-15:
`<img src="art/<name>-icon.svg" alt="<name> logo" width="96">`, then a
blank line, then the H1. The toolsmith backlog entry
01M9Y131E5KDFR1MP1M571T3VV adds the same shape to the skeleton README and
the `art/` rule to the toolsmith playbook. Keep the two in step.

## Decide whether: the skill guides are toolsmith shapes

Toolsmith contract clause C8.1 says that a tool that ships an LLM-shaped
workflow ships it as a shape, with a flow asset in `assets/flows/`. The
skill guides in `assets/guide/` have steps, plumbing calls and decision
points. lds ships no flow asset. Decide whether the guides are shapes. If
they are, C8.6 asks for the grouped `plumbing toolsmith` layout. The
[v1.12 review](toolsmith-contract-v1-12-decisions.md) records the question.

## A verb to remove a project override

`lds asset export` writes a project override and records it. No verb
removes the override and its manifest entry. Today a user does a hand
edit: delete the file below `.lds/assets/`, and delete its entry in
`.lds/manifest.yaml`. Add a verb that does both. Keep the recovery rules
of the other verbs for an edited override.

## Merge an edited export at asset update

`lds asset update` does not merge an edited export. It refuses, or
`--force` replaces the file after it saves the recovery data. A three-way
merge can use the retained base in `.lds/bases/`, the file and the new
shipped default. The [template merge](../specs/template-merge.md) draft
covers rendered pages only. Use its merge rules here too.

## Refuse a file path at asset update clearly

`lds asset update` takes asset names. With a file path, such as
`lds asset update .lds/assets/guide/create.md`, the refusal joins the path
to the assets folder again. The message then shows
`.lds/assets/.lds/assets/guide/create.md`, and the reason asks for "a safe
templates/ or guide/ asset name". Show the given text once. When the path
is below `.lds/assets/`, name the asset to give.

## Show how an override differs from the shipped asset

Inside a project, `lds asset <name>` prints the override. No command has
the single task to show its difference from the shipped asset. For a
recorded export with edits, `lds asset update <asset> --dry-run` shows a
diff as part of its refusal. An override that a person made by hand has no
entry, so that command refuses it. Add a way to see the diff for each
override.

## Decide whether: the amendment rules or the ADR templates change names

The decisions README names the "Decision section", the "Notes" and
"Rejected:" items. The template `adr-madr-full` has "Considered Options",
"Decision Outcome" and "Related ADRs" sections, and no "Notes". No lds
template asks for "Rejected:" items. Decide whether the README text or the
templates change.
