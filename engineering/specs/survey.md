# The survey

**Date**: 2026-12-11

**Status**: accepted

---

## Overview

`lds survey` finds the Markdown files of a project and sorts them. It
records each file, a suggested kind and the files that cite it, in a
survey state. The skill and the user then give each file a disposition:
shape it, move it to an `other/` folder, keep it in place, or ignore it.

The survey resumes. Each later run compares the project with the state,
and it reports what changed and what to do next. In a project that is
already set up, `lds survey` is the general "what needs to be done" check.

The survey is the first step of the setup mode. It comes before
`lds init`, because the init choices depend on what the project already
has.

**Related Documents**:

- [The survey reference](../reference/survey.md): the usage, the output
  and the exit codes of `lds survey`.
- [The fresh and shape routes](../product/routes.md): the mixed route
  that starts with a survey.
- [The shape route](shape-route.md): the manifest that the survey feeds.
- [ADR-0001](../decisions/0001-restart-lds.md): the CLI does the
  mechanics and the skill does the judgment.
- [ADR-0003](../decisions/0003-walk-up-project-root.md): how lds finds the
  project root.
- [ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md):
  the reviewed manifest and the verbatim extract.
- [ADR-0007](../decisions/0007-fallback-other-folders-in-both-tracks.md):
  the `other/` folders.

---

## Behavior

### Normal Flow

The first run of `lds survey` in a project with no survey state:

1. Find the project root. When a folder from the current folder upward
   holds `.lds/`, that folder is the root. Otherwise the current folder is
   the root. `--project-root` overrides both.
2. List the Markdown files with `git ls-files`. With `--untracked`, also
   list the untracked files that git does not ignore.
3. For each file, record its sha256 and its line count.
4. Suggest a kind for each file (see [Kinds](#kinds)).
5. For each file, list each file that cites it, as `path:line`. A
   tracked file that is not Markdown can cite it, and so can a Markdown
   file that stays or an lds page (see [Citations](#citations)).
6. Write `.lds/survey/manifest.yaml`.
7. Print a summary, and the next step.

Then the skill reads the files, and sets a disposition for each file that
has none. The user reviews the state as a git diff, as for the shape
manifest. The next run of `lds survey` prints the next step.

### Kinds

The CLI suggests one kind for each file. When more than one kind applies,
the first kind in this table wins.
A test can name a fixture by its path, so a cited fixture is still a
`fixture`.

| Kind | Rule | Default disposition |
| --- | --- | --- |
| `lds-page` | `.lds/config.yaml` exists, and the file is in a layer folder, a user type folder or an `other/` folder, or is the `README.md` of a track root. | none: lds manages it |
| `tool-state` | A folder in the path starts with `.`, for example `.wip/` or `.github/`. | `ignore` |
| `vendored` | A folder in the path is `vendor` or `node_modules`. | `ignore` |
| `fixture` | A folder in the path is `testdata`, `fixtures` or `__fixtures__`. | `ignore` |
| `legal` | The name starts with `LICENSE`, `NOTICE` or `COPYING`, or a folder in the path is `third-party`. | `stay` |
| `cited` | A citing file names the file (see [Citations](#citations)). | none |
| `root-readme` | The file is `README.md` in the project root. | none |
| `local-readme` | The file is a `README.md` in a folder that also holds tracked files that are not Markdown. | `stay` |
| `doc` | Any other Markdown file. | none |

The CLI does not write a default disposition into the state. A file of
the kind `cited`, `root-readme` or `doc` waits for a disposition. A file
of another kind counts as decided.

Other Markdown in a track, such as `docs/notes.md` after `lds init`, gets
its normal kind.

### Citations

A file cites a Markdown file in one of four ways:

- It names the path of the file, from the root or from its own folder.
- It names the base name of the file, such as `DECISIONS.md`, with a
  folder in front of it or none. This counts only when the base name is
  distinctive: no other Markdown file has the same name, the stem has
  at least five characters, and the stem is not a common one
  (`readme`, `index`, `changelog`, `contributing`, `license`, `notes`,
  `todo`, `history`, `authors`, `security`). A test file does not cite a
  file by base name, because a test often writes a file with the same
  name as a doc. A test file still cites a full path.
- It names the stem of the file in upper case, such as `DECISIONS`, with
  a hint next to it. See the stem rule below.
- It names a folder path, such as `docs/guides/` or `docs/guides/**`.
  The folder cites each Markdown file below it. These rules apply:
  - Only a docs folder counts: no listed file that is not Markdown is
    in it, at any depth. The listed files are the ones that the run
    surveys, so `--untracked` adds the untracked files. An image (`png`,
    `jpg`, `jpeg`, `gif`, `svg`, `webp`, in any case) and a placeholder
    (`.gitkeep`, `.keep`) do not count. A folder with code in it gets no
    folder citation as a whole.
  - A folder with one segment counts only with the `/` after it, as in
    `docs/`.
  - A `/` that a name follows is a file path. A `/` that a single `*`
    follows is a pattern, so `docs/*.md` in a CI file cites nothing by
    folder. This gap is known.
  - A path from the root does not name a folder when the citing file has
    a folder of the same text below its own folder.

The stem rule covers code that says "DECISIONS D12" or "DECISIONS §5.3"
with no extension. A stem counts when all of these are true:

- The stem is upper case: letters, digits, `_` and `-`, with a letter
  first. It has six letters or more, as in `DECISIONS` or
  `RELEASE_NOTES`. Exactly one Markdown file has this stem in any case.
  The stem is not a generic one (the list above).
- The stem starts and ends a token, as a base name does. A stem with a
  `.` and a letter after it, as in `DECISIONS.md`, is a file name and the
  base-name rule handles it. So one file gives one entry only.
- A hint is next to the stem on the same line, before it or after it.
  Next to means that only gap characters sit between the two: a space, a
  tab, a quote (`"` or `'`), a backtick, a bracket (open or close), `*`,
  `,`, `:` and `;`. So "see: ARCHITECTURE" and "[D12] DECISIONS" count.
  A hint is one of these:
  - a section mark and a number, such as `§5.3`, `§ 5` or `¶¶ 2-3`
  - an ID: one to six capital letters, an optional `-`, and digits, such
    as `D12`, `ADR-3` or `R-7`. An encoding or a hash name, such as
    `UTF8`, `BASE64` or `SHA256`, is not an ID.
  - a section word and a number: "section", "subsection", "entry",
    "step", "item" or "rule", as in "entry 7"
  - a lead word just before the stem: "see", "per", "from", "under" or
    "according to". "in" is not a lead word.
- `-` is a token character, so "DECISIONS-§5" does not count.
- A word hint is in lower case or has a capital first letter: "see" and
  "See", not "SEE". So the SQL text `SELECT * FROM MIGRATIONS` does not
  count.
- A hint before the stem may have one "of" between it and the stem, as
  in `§5.3 of DECISIONS` or "step 3 of RUNBOOK". One "in" may sit there
  only after a section mark or an ID, as in `§5 in DECISIONS` or
  `D12 in DECISIONS`. After a section word, "in" does not count: "step 3
  in UPDATE mode" is not a citation. A lead word needs no such word.
- A test file does not cite by stem.

A stem with no hint, as in `(DECISIONS)` or `const MIGRATIONS = 4`, does
not count. A lower-case stem does not count.

The files that cite are the tracked files that are not Markdown, and the
Markdown files that stay: a file with the disposition `stay`, or a file
that a tracked file that is not Markdown cites and that has no
disposition yet. A Markdown file in a folder that starts with `.`, in
`vendor/` or `node_modules/` never cites. A page that lds manages cites
only as the rules below say. A page that lds manages is never a base-name,
stem or folder target.

A file does not cite itself. A test file cites neither by base name, by
stem nor by folder. It still cites a full path.

A page that lds manages (an `lds-page`) cites a file in two ways only:
it names the path of the file, or it links the file with a Markdown link.
The link can be inline, or a full or collapsed reference. The survey
decodes a percent-encoded target. It resolves the target from the folder
of the page and drops any `#fragment`.

These links give no link citation: a link in a code span, an image, an
absolute target, an external target, a target with a `?query` and a target
outside the root. The rules are the ones of `lds check`. The path rule
still reads the text of a code span or an image. So `![i](evidence/a.md)`
cites `evidence/a.md` by its path. In the prose of a page, a path that
starts with `./` is a path from the root.

An `lds-page` does not cite by base name, stem or folder,
because the prose of a page names these without a citation. An `lds-page`
cites only a file that is not an `lds-page`, so the state stays short.
A path with no folder, such as `README.md`, counts as a base name here.
So an `lds-page` cites a file in the root only by a link.
The citation does not change the kind of the citing page.

A file in a fixture folder does not cite another file, whatever its type.
A test file can name a fixture, and the fixture stays a `fixture`.

The state stays small:

- A base-name, stem or folder citation records one `cited_by` entry for each
  citing file: the first line. A full path records each line.
- A file records at most 20 `cited_by` entries, the first 20 in path
  order. The field `cited_more` holds the count of the others. The kind
  still counts them.

The survey needs the base name, because code often says "see
DECISIONS.md D12" with no path. It needs the folder, because a CI file or
a rule file often names a docs folder. It needs the Markdown citers, because
a rule file that a tool reads can name a doc that a move would break.

A `cited` file can be a runtime asset, such as a file that a `//go:embed`
line loads. It can also be a doc that a CI file or a code comment points
to. The skill reads the citations to tell the two cases apart.

### Dispositions

| Disposition | Meaning |
| --- | --- |
| `shape` | The shape route sorts the ranges of the file into the layers and the user types. |
| `move-other` | The file moves whole into the `other/` folder of the track that `track` names ([ADR-0007](../decisions/0007-fallback-other-folders-in-both-tracks.md)). |
| `stay` | The file stays in place. lds does not change it. |
| `ignore` | The file is not documentation. lds does not change it. |

`move-other` follows the last-choice rule of ADR-0007. The skill reads the
file first. It shapes the useful ranges before it moves the rest to
`other/`. In a shape manifest, one file can have some ranges in the layers
and its other lines in one entry under `other/`.

Only a file with no lasting fact moves whole. A file never moves whole when
code cites it by name, by a rule number or by an ID. A file with a decision
table never moves whole either. The survey cannot tell these cases, so the skill
checks the citations and reads the file. The `track` field is only for
`move-other`.

### State Machine

```text
none ──lds survey──▶ open ──all decided──▶ decided ──shape closed──▶ settled
                       ▲                     │                        │
                       └──files changed──────┴────────────────────────┘
```

| State | Description | Transitions |
| --- | --- | --- |
| none | No `.lds/survey/manifest.yaml` exists. | → open (on `lds survey`) |
| open | At least one file has no disposition. | → decided (when each file has one) |
| decided | Each file has a disposition, and some `shape` or `move-other` files still exist. | → settled (when `lds shape close` removes the last of them); → open (on a new or changed file) |
| settled | Each remaining file is `stay` or `ignore`. | → open (on a new or changed file) |

The state file stays in the settled state. It records the `stay`
and `ignore` choices, so that a later run does not ask again.

### What a later run reports

Each run writes its warnings to stderr. One of them says that the git
work tree has changes, and the survey still runs. On stdout the run prints
the counts and the lists of files. The last line is the next step. It is
the first one that applies, in the order of this list:

1. The new, changed and deleted files since the last run. A new file gets
   a kind and no disposition. A changed file keeps its disposition, and
   the run marks it `changed`. The next step is to check each changed
   file that has a disposition. The `changed` mark stays until the skill
   removes it. When the kind of a file changes between runs, the run
   says so.
2. The files that have no disposition.
3. `lds init`, when `.lds/config.yaml` does not exist.
4. `lds shape scan`, when a `shape` or `move-other` file is not in the
   shape manifest, or a `move-other` file has no entry.
5. The next shape verb, when the shape manifest exists:
   - `lds shape scan` for a source that changed
   - `lds shape validate` for a finding, and for a missing source
   - recovery instructions for a changed page without a matching baseline
   - `lds shape extract` for a page not written yet, and for a
     former-ID page that differs from the aliases
   - `lds shape close` when each page matches or has a matching
     [extraction record](shape-route.md#extraction-evidence).
6. The number of error findings from `lds check`.
7. "nothing to do".

`--fresh` deletes the survey state, and runs as the first run.

---

## Data Schema

### Survey state

The survey state is at `.lds/survey/manifest.yaml`. The CLI writes every
field except `disposition`, `track` and `note`.

```yaml
version: 1
head: 3f2a9c1              # the commit at the last run that changed the files
dirty: false               # the work tree had changes at the last run
files:
  docs/tooling.md:
    sha256: "…"
    lines: 90
    kind: cited
    cited_by: [Makefile:12, scripts/release.sh:8]
    disposition: shape
    note: build setup and the release steps
  docs/release/HANDOFF.md:
    sha256: "…"
    lines: 140
    kind: doc
    disposition: move-other
    track: engineering
  assets/prompts/system.md:
    sha256: "…"
    lines: 60
    kind: cited
    cited_by: [assets/embed.go:7]
    disposition: stay
    note: runtime asset, embedded in the binary
```

| Field | Type | Required | Default | Description |
| --- | --- | --- | --- | --- |
| `version` | integer | yes | 1 | The schema version. |
| `head` | string | yes | none | The commit at the last run that changed `files`. |
| `dirty` | boolean | yes | none | The work tree had changes at that run. |
| `files` | map | yes | none | One entry for each Markdown file, by its path from the root. |
| `sha256` | string | yes | none | The hash of the file at the last run. |
| `lines` | integer | yes | none | The line count of the file. |
| `kind` | string | yes | none | The suggested kind (see [Kinds](#kinds)). |
| `cited_by` | list | no | empty | The first 20 `path:line` entries that cite this file. |
| `cited_more` | integer | no | 0 | The number of citations beyond those 20. |
| `changed` | boolean | no | false | The file changed since the run that set its disposition. |
| `disposition` | string | no | none | `shape`, `move-other`, `stay` or `ignore`. |
| `track` | string | no | none | `engineering` or `user`. Only with `move-other`. |
| `note` | string | no | none | A short reason from the skill, for the review. |

### Validation Rules

- `disposition` is one of the four values.
- `track` is present when the disposition is `move-other`, and absent in
  the other cases.
- `track: user` needs a user track in `.lds/config.yaml`. Before
  `lds init`, when the config does not exist, the survey accepts it.
- Each path in `files` is a relative path inside the root, with no `..`.

---

## Examples

### Example 1: A project with design records in `docs/`

- **Input**: a project with `README.md`, `docs/tooling.md` (two CI files
  cite it), `docs/release/HANDOFF.md`, and `assets/prompt.md` (embedded).
  No `.lds/` exists.
- **Behavior**: `lds survey` writes the state with the kinds
  `root-readme`, `cited`, `doc` and `cited`. No file has a disposition.
- **Result**: the run prints four files with no disposition, and the
  next step: decide them.

### Example 2: A later run after a new file

- **Input**: the state from example 1, with each disposition set. The
  user then adds `docs/notes.md`.
- **Behavior**: `lds survey` adds `docs/notes.md` with the kind `doc` and
  no disposition.
- **Result**: the run prints one new file, and the next step: decide it.

---

## Edge Cases

### Not a git repository

- **Scenario**: the root is not in a git work tree.
- **Behavior**: `lds survey` refuses with `refusal.not-git`.
- **Rationale**: the survey uses git to tell tracked files from
  generated and ignored files.

### A survey before `lds init`

- **Scenario**: the survey writes `.lds/survey/` in a project with no
  `.lds/config.yaml`.
- **Behavior**: `lds init` writes the config as normal. Until then,
  `lds check` and `lds new` report that the config is missing.
- **Rationale**: the init choices depend on the survey, so the survey
  comes first.

### A symbolic link

- **Scenario**: a listed path is a symbolic link.
- **Behavior**: the survey skips it and writes a warning.
- **Rationale**: `lds init` and `lds new` do not follow a symbolic link
  on a path that they read, and the survey does the same.

### A changed file with a disposition

- **Scenario**: a file with the disposition `shape` changes after the
  skill sets the disposition.
- **Behavior**: the survey keeps the disposition and sets `changed`.
- **Rationale**: the skill must check that the disposition still fits.

---

## Error Handling

| Error Condition | Error Code/Type | Message | Recovery |
| --- | --- | --- | --- |
| The root is not in a git work tree | `refusal.not-git` | the survey needs a git work tree | Run `git init`, or run lds in the repository. |
| The state file does not parse, or breaks a validation rule | `refusal.survey-invalid` | the path, the line and the rule | Fix that line. For a YAML error, quote a value that holds a colon followed by a space, or a `#`. Do not run `lds survey --fresh`: it drops every disposition. |
| A path that lds writes is a symbolic link | `refusal.unsafe-path` | the path | Remove the link. |
| `git` fails | `internal.git` | the git error | Fix the git repository. |

---

## Integration Points

### With the shape route

When the survey state exists, `lds shape scan` with no paths scans each
`shape` and `move-other` file. For each `move-other` file, it also writes
a whole-file entry with the target in the `other/` folder of the track.
The target keeps the path of the file below the track root that holds
it. A file outside both track roots keeps its path below the project
root. For example:

- `docs/handoffs/2026-11.md` with `track: user` →
  `docs/other/handoffs/2026-11.md`
- `docs/release/HANDOFF.md` with `track: engineering` →
  `engineering/other/release/HANDOFF.md`

**Data Flow**:

```text
lds survey ──▶ .lds/survey/manifest.yaml ──▶ lds shape scan ──▶ .lds/shape/manifest.yaml
```

### With `lds init` and `lds check`

`lds init` and `lds check` write a warning when the user track root holds
Markdown outside its four type folders and `other/`. The warning names
`lds survey` as the next step. A valid survey state suppresses this warning
for each file with a disposition. A folder count includes only its
undecided files. Missing, unreadable or invalid state suppresses nothing.

In `lds check` the warning is an advisory finding
(`layout.user-unsorted`). It covers each folder in the track root, and
each Markdown file there that the root README links. A file that the
README does not link gets `index.page-unlinked` only, and that message
names `lds survey` too. Files with `shape` or `move-other` dispositions
are sources awaiting shaping, so they get no `index.page-unlinked` finding.
Other index and layout rules stay in effect.

When `lds init` creates the user track README, its `stay` template variable
links each existing `stay` Markdown file directly in that track root.
It uses the page title and a safe relative link. It lists no nested,
hidden, missing or symbolic-link file, and it omits the README itself.
An empty list gives no section. The generated links are recorded in the
template manifest, so they cause no `index.readme-drift` finding.

Existing READMEs keep their recorded templates and hand edits. `init`
does not change them. `new` keeps updating the index variable of its
page's folder with the recorded template. To add or refresh generated
`stay` links in an existing README, use `lds template update <user root>/README.md`.
The shipped user README template has the `stay` variable. An override
needs that variable too. The update refuses hand edits without `--force`,
as the [template-update rules](template-update.md) require.

In `lds init` the warning is a line on stderr and an entry in the
`warnings` list of the `--json` output. Neither changes the exit code.

### With the skill

The setup mode of the skill runs `lds survey` first. It proposes the init
choices, the dispositions and the first pages in one message, and waits
for the user before it runs `lds init`.

---

## Implementation Notes

- The citation search reads each tracked file that is not Markdown, and
  each Markdown file that stays. It skips a file that holds a NUL byte,
  a file over 2 MiB, each file under `.lds/`, and each file under
  `vendor/` or `node_modules/`.
- A run that changes no file entry leaves the state file as it is, even
  when `HEAD` moved. So a committed state stays clean after a read-only
  run. `head` and `dirty` change only with the files.
- The search looks for the path as plain text. A base name and a folder
  follow the same token rule, except that a base name may follow a `/`
  (see [Citations](#citations)). The path must start a
  token: the character before it is not a letter, a digit, `_`, `-`, `.`
  or `/`. A path that starts with `./` still counts. The same rule
  applies after the path.
- The survey builds the map of stems once. It looks up each token of six
  letters or more, and tests the hint only for a stem that names a file.
- A file also names a Markdown file by its path from the folder of the
  citing file, when the Markdown file is below that folder.
- A Go file also cites each Markdown file that one of its `//go:embed`
  patterns takes. The pattern is relative to the folder of the Go file.
  A folder pattern takes the files below it. Names that start with `.`
  or `_` need the `all:` prefix. Embed patterns of other languages stay
  an open question.
- The search does not find a citation by a name with no extension, for
  example "the conventions doc". The skill reads the text for those. An
  upper-case stem with a hint is the exception (see
  [Citations](#citations)).
- The survey writes only in `.lds/survey/`.

---

## Open Questions

- [ ] Do the writing verbs run as a dry run by default when the work tree
  has changes?
- [ ] Does `lds survey` find embed patterns for other languages than Go?
- [ ] Does an ID alias record the table or the repository that the ID
  comes from?

---

## Revision History

| Version | Date | Changes |
| --- | --- | --- |
| 0.1 | 2026-12-11 | The initial draft, from a survey of six test projects. |
| 0.2 | 2026-12-11 | After the evaluation runs: base-name, folder and Markdown citations; `head` changes only with the files; the YAML error gives no `--fresh` hint. |
