# Survey

**Date**: 2026-12-11

---

## Synopsis

```sh
lds [global-options] survey [--untracked] [--fresh]
```

Find the Markdown files of a project, and suggest a kind for each. Record
them, with the files that cite them, in the survey state. The
[survey spec](../specs/survey.md) gives the design and the reasons.

---

## Global Options

| Option | Short | Description | Default |
|--------|-------|-------------|---------|
| `--project-root` | | Name the project root. The root needs no `.lds/` folder. | The nearest folder upward that holds `.lds/`, else the current folder |
| `--json` | | Print one JSON value on stdout. | `false` |
| `--verbose` | `-v` | Write extra diagnostic lines on stderr. | `false` |
| `--help` | `-h` | Show help. | - |

---

## Commands

### `survey`

Survey the Markdown files of a project. The first run writes
`.lds/survey/manifest.yaml`. A later run compares the project with the
state, keeps each disposition, and prints the next step. The survey
writes only in `.lds/survey/`.

`init` and `check` do not repeat the user-unsorted warning for files with
dispositions in valid survey state. Folder counts include undecided files
only. `check` also omits unlinked-page findings for `shape` and `move-other`
sources. Invalid state leaves the ordinary findings in effect.

New user track READMEs link `stay` files directly in that track root.
Existing READMEs keep their templates and hand edits. Use
`lds template update <user root>/README.md` to add or refresh generated
links. A template override needs the `stay` variable. The update refuses
hand edits without `--force`.

The root must be in a git work tree. The survey lists the files with
`git ls-files`. It skips a symbolic link and writes a warning.

**Usage**:

```sh
lds survey [--untracked] [--fresh]
```

**Options**:

| Option | Short | Description | Default |
|--------|-------|-------------|---------|
| `--untracked` | | Also list the untracked files that git does not ignore. | `false` |
| `--fresh` | | Drop the survey state, and run as the first run. | `false` |

**Examples**:

```sh
lds survey
lds survey --untracked
lds survey --fresh --json
```

#### Kinds

A file gets one kind. When more than one kind applies, the first row wins.

| Kind | Rule | Default disposition |
|------|------|---------------------|
| `lds-page` | `.lds/config.yaml` exists, and the file is in a layer folder, a user type folder or an `other/` folder, or is the `README.md` of a track root. | none: lds manages it |
| `tool-state` | A folder in the path starts with `.`. | `ignore` |
| `vendored` | A folder in the path is `vendor` or `node_modules`. | `ignore` |
| `fixture` | A folder in the path is `testdata`, `fixtures` or `__fixtures__`. | `ignore` |
| `legal` | The name starts with `LICENSE`, `NOTICE` or `COPYING`, or a folder in the path is `third-party`. | `stay` |
| `cited` | A citing file names the file (see Citations). | none |
| `root-readme` | The file is `README.md` in the project root. | none |
| `local-readme` | The file is a `README.md` in a folder that also holds tracked files that are not Markdown. | `stay` |
| `doc` | Any other Markdown file. | none |

The survey does not write a default disposition into the state. A file of
the kind `cited`, `root-readme` or `doc` waits for a disposition. The
other kinds do not wait.

#### Citations

A tracked file that is not Markdown cites a Markdown file when it names
the path of the file as plain text. It can write the path from the root,
or from its own folder. A Go file also cites each file that a
`//go:embed` pattern takes. A Markdown file that stays cites in the same
way. A file that stays has the disposition `stay`. A file that code cites
and that has no disposition yet counts too.

A file also cites a Markdown file when it names the base name of the
file, such as `DECISIONS.md`. It also cites each file below a folder
that it names, such as `docs/guides/` or `docs/guides/**`.

A base name counts only when it is distinctive:

- No other Markdown file has it.
- Its stem has five characters or more.
- The stem is not `readme`, `index`, `changelog`, `contributing`,
  `license`, `notes`, `todo`, `history`, `authors` or `security`.

A file also cites a Markdown file by its upper-case stem, such as
`DECISIONS`, with a hint next to it on the same line:

- a section mark and a number, such as `§5.3` or `¶ 4`
- an ID, such as `D12` or `ADR-3`
- a section word and a number, such as "entry 7" or "step 3"
- a lead word just before the stem: "see", "per", "from", "under" or
  "according to"

The stem has six letters or more, and no other Markdown file has it in
any case. `(DECISIONS)` has no hint, so it does not count. `DECISIONS.md`
is a base name, so it gives one entry only. A hint word is in lower case
or has a capital first letter.

A page of the kind `lds-page` cites a file that is not an `lds-page` in
two ways only. It names the path, or it links the file with a Markdown
link. The link can be inline, or a full or collapsed reference.

The survey decodes a percent-encoded target. It resolves the target from the folder
of the page and drops any `#fragment`. A target with a `?query`, an
external target, an absolute target and a target outside the root cite
nothing, as in `lds check`. An image or a link in a code span gives no
link citation, but its text still counts as a path.

A page does not cite by base name, stem or folder. A path with no folder,
such as `README.md`, counts as a base name, so a page cites a root file
only by link. A file in a fixture folder does not cite another file,
whatever its type.

A test file cites neither by base name, by stem nor by folder. A folder
counts only when it is a docs folder, with no listed file that is not
Markdown below it. An image and a `.gitkeep` or `.keep` placeholder do
not count. A folder with one segment counts only with the `/` after it.
The [survey spec](../specs/survey.md#citations) gives the rules.

#### The survey state

The state is `.lds/survey/manifest.yaml`. The survey writes every field
except `disposition`, `track` and `note`.

| Field | Meaning |
|-------|---------|
| `version` | The schema version, `1`. |
| `head` | The commit at the last run that changed `files`. A run that changes nothing else leaves it as it is. It is empty when the repository has no commit. |
| `dirty` | The work tree had changes at that run. |
| `files` | One entry for each Markdown file, by its path from the root. |
| `sha256`, `lines` | The hash and the line count of the file at the last run. |
| `kind` | The suggested kind. |
| `cited_by` | The first 20 `path:line` entries that cite the file. A base-name, stem or folder citation gives one entry for each citing file. |
| `cited_more` | The number of citations beyond the first 20. |
| `changed` | The file changed since the run that set its disposition. The skill removes it after it checks the disposition. |
| `disposition` | `shape`, `move-other`, `stay` or `ignore`. |
| `track` | `engineering` or `user`. It is required with `move-other`, and it is not allowed with another disposition. `user` needs a user track in the config, when the config exists. |
| `note` | A short reason from the skill. |

A state that does not parse, or that breaks a rule, is
`refusal.survey-invalid`. The message names the file, the line and the
rule. For a YAML error, it tells you to quote a value that holds a colon
and a space, or a `#`. It does not suggest `--fresh`, because
`--fresh` drops every disposition.

#### Report of a later run

A run keeps the disposition, track and note of each file that still
exists. It reports the new, changed and deleted files, and each file
whose kind changed. It sets `changed: true` on a changed file that has a
disposition. It writes a warning when the git work tree has changes.
Changes under `.lds/survey/` do not count. Then it
prints the first step that applies:

| Step (`next.step` in JSON) | Message |
|------|---------|
| `check-changed` | A file has a disposition and `changed: true`. Check that the disposition still fits. |
| `decide` | A file waits for a disposition. |
| `init` | `.lds/config.yaml` does not exist. Run `lds init`. |
| `shape-scan` | A `shape` or `move-other` file is not a source of the shape manifest, or a `move-other` file has no entry in it. Also a source of the manifest changed. Run `lds shape scan`. |
| `shape-next` | The message names the next shape verb or explains how to recover a changed page without a baseline. See the [survey rules](../specs/survey.md) and [extraction evidence](../specs/shape-route.md#extraction-evidence). |
| `check` | `lds check` has error findings. |
| `none` | Nothing to do. |

#### Output

Text output gives the status of the state file and the file count. It
then gives the count for each kind, and one line for each new, changed,
deleted, flagged and undecided file. The last line is `next:`. Warnings
go to stderr.

JSON output has `schemaVersion: 1`, `root`, `state` (`created`,
`updated` or `unchanged`), `head`, `dirty` (the values of this run, not of the file), `first`, `files` and
`kinds`. It has the lists `new`, `changed`, `deleted`, `kindChanged`,
`flagged` and `undecided`. It ends with `checkErrors` (`-1` when the run did not check), `next`
and `warnings`.

---

## Environment Variables

The survey reads no environment variable of its own. It runs `git`, so
the git variables apply.

---

## Exit Codes

| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | General error, such as an invalid config (`validation.config`) |
| `2` | Invalid arguments |
| `3` | Refusal: `refusal.not-git`, `refusal.survey-invalid` or `refusal.unsafe-path` |
| `4` | Internal error, such as `internal.git` when git fails |

---

## See Also

- [The survey spec](../specs/survey.md)
- [The fresh and shape routes](../product/routes.md)
- [ADR-0007](../decisions/0007-fallback-other-folders-in-both-tracks.md)
