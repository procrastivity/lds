# Backlog

This page lists deferred work. Each item gives enough detail that a later
session can pick it up alone, without the other items. An item leaves this
page when its work merges, when the user declines it, or when it no longer
applies. The commit message that removes it gives the reason.

## Limit the other/ index

An `other/` folder can hold hundreds of handoff notes, and its README
lists each one. Shorten a long index, for example with one line for each
subfolder. The evaluation runs show how large the folders grow.

## Follow a changed survey entry

`lds shape scan` writes the whole-file entry of a `move-other` file once.
Two later changes make the entry stale:

- The user changes the `track` of the file. The entry keeps its old
  target, and no command reports it.
- The source grows, so the `lines: 1-N` of the entry is too short. The scan
  keeps the range, and `lds shape validate` reports `shape.gap`.

Find such an entry, for example with the `reason` that the scan writes.
Then update the entry or report the difference.

## Add a verb to set a survey disposition

The setup guide tells the agent to edit `disposition`, `track` and `note`
in `.lds/survey/manifest.yaml` by hand. The evaluation runs showed two
problems:

- A note with an unquoted colon broke the YAML. The guide now says to
  quote it.
- Two runs set many dispositions with a script, because the files followed
  a path pattern: 121 of 178 in one run, and all 96 in a run on lds itself.

The user decided on 2026-12-22 to add a verb, such as
`lds survey set <path or glob> <disposition>`. It checks the values, keeps
the file format and takes a glob.

The verb also covers the drop of a source after a scan. Today that takes
two steps: set the disposition to `stay` or `ignore`, then run
`lds shape scan --remove`. A plain `lds shape scan` adds the source again
while the disposition is `shape`. Let one command do both.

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
- Look for former IDs that come from another repository. One test project
  cites such decision IDs in its code comments. After the runs, ask the
  user whether an alias records the table or the repository of its ID.

## Rewrite the anchors when extract splits a file

In-file anchors, `(#anchor)`, become dead anchors in another page when the
heading goes to another entry. `lds check` reports them as
`link.anchor-missing` after the extract, and the agent fixes each one by
hand. A link to `<source>#<anchor>` breaks at close.

`lds shape extract` knows which entry holds each source heading. Rewrite
such links to `page.md#anchor`. Or write a map from source ranges to pages
that `lds shape close` keeps, so that a lint can resolve former step and
section numbers.

## An advisory for a page with no H1

A layer page that starts at an H2 and has no H1 passes `lds check`. Add an
advisory finding, such as `title.missing`.

## Remove the empty folders at close

`lds shape close` deletes the sources and keeps their folders, also when a
folder is then empty. Remove each empty parent folder.

## Print the survey next step after approval

After the dispositions, `lds survey` prints "next: run lds init". That
comes before the user approves the proposal. Print "send the proposal",
and then "after approval, run lds init".

## An evaluation run of the drift guide

`assets/guide/drift.md` has had no cold agent run. Run it on a copy of a
test project in two ways:

- a known change: give the session a commit range that changes a command
  or a config key
- a sweep: give the session the prompt "audit the docs against the code"

Check that the session sends one proposal and edits no page before
approval. Check that it finds the missing pages, the stale facts and an
ADR that the code departs from, and that it offers both options for that
ADR. Record the findings without project names.

## Run behavior files in the drift mode

The drift guide reads `.feature` files as claims and does not run them.
The user decided on 2026-12-22 to defer a run step until an adoption
runs its behaviors with a Gherkin runner. No adoption does today. Then
let the drift guide run the behaviors and report each failed scenario.
The authority order already ranks behaviors above the product layer only
when they run in CI and pass.

## A guide for the refine mode

[ADR-0005](../decisions/0005-one-skill-no-project-copies.md) gives
lds-old's `refine.md` to the skill mode refine: placement, duplication,
ADR coverage and clarity. The
[skill and CLI](../architecture/skill-and-cli.md) page names the mode,
but it has no guide and no route in the skill.

Some parts exist:

- `lds check` reports the size thresholds (`size.*`) and an appendix
  that its parent does not link (`appendix.unlinked`).
- `lds new appendix` moves long material to an appendix.
- The create guide has the layer table and the ADR test.
- The [appendices](../specs/appendices.md) spec gives the "always
  appendix" patterns to the refine mode: complete files, error catalogs
  and shell scripts.

Write `assets/guide/refine.md`, and add a route to the skill router. The
guide checks these, in a scope that the user chooses (the tracks, one
layer or one page):

- Placement: each fact in its layer.
- Duplication: one canonical place for each fact, and links elsewhere.
- The links between layers, such as a spec to its ADRs.
- ADR coverage: a choice in a spec that passes the ADR test.
- The "always appendix" patterns.
- Clarity.

Like the drift guide, it sends one proposal and edits no page before the
user approves. Reuse the create guide for the layer table, the ADR test
and the authority order. ADR-0005 also gives the required template
headings to `lds check`. That check does not exist, and it is separate
work.

## A guide for the accuracy mode

ADR-0001 and ADR-0005 name the skill mode accuracy. It comes from
phases 6 to 8 of lds-old's `migrate-to-two-track.md`: read each user page
again against the real behavior of the product. The mode has no guide
and no route in the skill.

Write `assets/guide/accuracy.md`. The guide runs the commands and steps
of each user page in a copy of the project in a temporary folder, and
compares the result with the page. The user track is last in the
authority order, so a conflict means that the user page is wrong. The
guide fixes the page, or writes a `TODO:` stub for a fact that it cannot
confirm. It sends one proposal before it edits a page.

Decide whether accuracy stays its own mode, or becomes a step of a drift
sweep. ADR-0005 keeps it separate. The drift guide already compares the
user pages with the code surface, but it does not run their steps.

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
  docs for this project". The setup mode runs `lds survey` first, and it
  sends a proposal before `lds init`.
- "Next steps" sends a project with Markdown docs to `lds shape`.

No user page tells how to set up docs in a project that has Markdown
files. Add a guide in `docs/guides/` for the mixed route: the survey, the
proposal, init, the shape route and the first pages. Then fix the two
parts of the tutorial and link them to the guide.

## Report a stale page entry in the manifest

ADR-0002 planned that `lds check` reports the manifest entry of a moved
or deleted page, and that a mechanical fix-up updates it. Its amendment
of 2026-12-22 records that neither exists. `lds check` reads only the
entries of READMEs (`internal/verbs/check/manifest.go`). Add a finding
for a recorded page that is missing, and a fix-up that drops or moves
its entry.

## Keep a hand edit of a former-ID row

`lds shape extract` replaces the rows of
`engineering/reference/former-ids.md` whose Source is a source of the
shape manifest. The page has no manifest entry and no recorded hash. So
extract replaces a row that a person edited by hand, and it says nothing.
The amendment of 2026-12-22 to ADR-0002 calls the merge a mechanical
edit, and it names this gap. Detect such an edit, for example with a
recorded hash for each row, and refuse it without `--force`.

## Leave fixtures out of the base-name count

Markdown in a fixture folder still counts in `distinctBase` and
`stemTargets`. A fixture with the same name as a real doc makes the base
name of the doc not distinctive. Then the base-name and stem citations of
the doc stop. Leave the fixture files out of both counts.

## Point to an upgrade for an unknown survey kind

An lds binary refuses a survey state that holds a kind that it does not
know, with `refusal.survey-invalid`. The message tells the user to fix
that line by hand. But a newer lds can have written the kind.

The user decided on 2026-12-22 that a new kind does not bump the state
version. Instead, let the message say that a newer lds can have written
the file, and tell the user to upgrade lds.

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

## Report fewer false orphan rows

`content.split-table` (`OrphanRows` in `internal/markdown/blocks.go`)
reports some rows that are not orphans:

- `Tables()` undercounts a table that has a lazy non-pipe line in its
  body. The check reports the pipe rows after that line.
- `htmlComments` marks a whole line as comment when a comment opens and
  closes on it. A row such as `| 2 <!-- x --> |` then splits an orphan
  run, and the check reports the run twice.

Make `Tables()` agree with GFM, and mask only the comment span.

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

A new pending kind does not bump the state version (see "Point to an
upgrade for an unknown survey kind"). Before init, the default roots are only a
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

Step 8 of the setup guide tells the agent to trim the root README. The
runs showed three gaps:

- The step does not tell the agent to check a README fact against the code
  and `lds <verb> --help` before it moves the fact into a page. In one run,
  chassis text that is false for lds went from the README into a new
  reference page. The reference page is in the authority order, and the
  root README is not.
- A contributor "Develop" block is setup and build at once. Two runs kept
  it in the README and copied it into a page, so the facts are in two
  places.
- Install detail for users, such as version pins and the unstable channel,
  went to an implementation page, in the layer for short-lived pages.

In step 8, say to check each fact against the code first. When the fact
conflicts with the code, write a `TODO:` and tell the user. Say that a fact
lives in one place: the README keeps it, or a page keeps it and the README
links to it. Say that install detail stays in the README or goes to a user
page.

Step 8 already sends lasting build, release and config facts to
`reference`, as the user decided on 2026-12-22.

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
- Put an image that a docs page shows in `docs/images/`, not next to its
  page. The user decided this on 2026-12-22.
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

## Make the amendment rules fit each ADR template

The decisions README names the "Decision section", the "Notes" and
"Rejected:" items. The template `adr-madr-full` has "Considered Options",
"Decision Outcome" and "Related ADRs" sections, and no "Notes". No lds
template asks for "Rejected:" items.

The user decided on 2026-12-22 that the README text changes, and the ADR
templates stay. Change `assets/templates/readme-decisions.md` so that its
rules fit the sections of each ADR template. Copy the old bytes to the
template history first, as `AGENTS.md` says.
