# lds guide: keep the docs current with the code

Use this guide when the docs must follow the code. It has two triggers:

- **A known change**: a diff, a commit range, a pull request, or a
  change that the user names.
- **A sweep**: the user asks for an audit of the docs against the code,
  for example before a release.

lds does the mechanics. You find each place where the docs and the code
differ, and you propose the fixes. The user approves the proposal before
you edit a page.

## Steps

1. Check that `.lds/config.yaml` exists. When it does not, follow
   `lds asset guide/setup.md` instead. Read the config for the track
   roots and the layers that are off.
2. Run `lds check`. Keep its errors for the proposal. A broken link or
   anchor is drift too.
3. Find the scope.
   - Known change: read the change, for example with
     `git diff <range>` and `git log <range>`. List each change by its
     kind in the table below.
   - Sweep: list the code surface. Look at the commands and their flags
     (run `--help` for each one), the config keys and their defaults,
     the environment variables, the error codes, the output formats
     (such as JSON fields), the public API, and the build and release
     steps.
   - Leave out pages for planned work, such as a draft spec or a
     proposed ADR. They describe code that does not exist yet. That is
     not drift.
4. Find the pages for each item. Search both tracks for its names, such
   as the command, the flag, the key, the file path or the error code.
   When `.lds/survey/manifest.yaml` exists, read it. A code file that
   cites a page names a page to check. Do not run `lds survey` or
   `lds shape scan`, because both write state.
5. Compare each page with the code. Read the pages in the authority
   order of `lds asset guide/create.md`, the highest page first. Check
   each fact in the code, or run a command that only reads. To check a
   command that writes, such as a transcript of `init`, run it in a
   copy of the project in a temporary folder, never in the project.
   Build the project's own binary in a temporary folder too.
   Sort each difference into one of the finding kinds below.
6. Send the one proposal message (see below). Stop. Do not edit a page
   before the user approves.
7. After approval, apply the fixes.
   - When the user chose to change a decision, write the ADR amendment
     or the new ADR first. The other pages follow it.
   - Edit the authoritative page first. Then update each lower page that
     repeats the fact or depends on it, in the authority order. The user
     track comes last.
   - Remove each copy of a fact that has its canonical place on another
     page, and link to that page.
   - Make each approved new page with `lds asset guide/create.md`.
   - For an ADR, follow the ADR change policy in
     `lds asset guide/create.md`. Never edit the body of an accepted ADR.
     When the change needs a line that the ADR does not have, such as
     the Decision-Makers line, ask for it in the proposal. Do not add it
     on your own.
   - Write only the facts that you know. When a fact is missing, write a
     `TODO:` stub.
8. Run `lds check`. Fix every error before you commit.
9. Commit the pages. For a known change, commit them with the code
   change when the user agrees. For a sweep, commit them as a docs
   change.
10. In the final message, list what you changed and what stays open: the
    findings that the user declined, the `TODO:` stubs, and the code
    fixes that nobody made yet.

## Where to look first

| What changed | Read first | Then check |
| --- | --- | --- |
| A choice that passes the ADR test | `decisions` | `architecture`, `specs` |
| A part of the system, or how parts connect | `architecture` | `specs`. Apply the ADR test to the change. |
| How a feature works, or a bug fix that changes it | `specs` | `behaviors`, `reference`, the user track |
| A command, a flag or an option | `reference` | `specs`, the user track, the root README |
| A config key, a default or an environment variable | `reference` | `specs`, the user track |
| An error code or a message | `reference` | `specs`, the user track |
| A dependency, the build or the release | `reference`, `implementation` | the root README |
| A removed feature | each layer | the user track, the root README |

The ADR test is in `lds asset guide/create.md`. Most changes do not need
an ADR.

## Finding kinds

- **Stale**: a page states a fact that the code no longer has, such as
  a wrong default or a removed flag. Propose the edit.
- **Missing**: the code has a command, a key, a field or a feature that
  no page covers. When a page covers the topic, propose a section or a
  line on it. Otherwise propose a page, with its layer and its `lds new`
  kind. Name only what is missing in the scope of this run.
- **Conflict between pages**: two pages disagree. The higher page in
  the authority order is correct. Propose an edit of the lower page.
  When the code agrees with the lower page, the higher page is stale.
  Propose both edits.
- **The code departs from an accepted ADR**: do not choose for the
  user. Propose both options, and let the user choose one for each
  finding:
  - Change the code so that it follows the ADR. This is a code change.
    Make it only when the user asks for it. Otherwise list it as an
    open item.
  - Change the decision. Name the form that the ADR change policy
    selects: an amendment, a new ADR that supersedes it, or a new ADR
    that extends it.
- **Stale text in the code**: help text, a message or a comment states a
  fact that the code or a page contradicts. This is a code change. List
  it as an open item, and fix it only when the user asks.
- **Unclear**: the code does not settle the fact. Ask the user, or
  propose a `TODO:` stub.

`behaviors` pages are `.feature` files. lds does not run them. Read each
scenario as a claim of a spec, and compare it with the code.

## The proposal message

Send one message with these sections, in this order, to the person who
asked. Send it once. Keep it short enough to approve in one reply. Group
the findings that share a page. On a sweep, keep each row to one line,
and put first the findings that break a command or a shipped guide.

1. **Scope**: the trigger, the change or the surface that you compared,
   and the `lds check` errors.
2. **Findings**: a table with the page, the finding kind, the evidence
   (a file and line, or a command and its output) and the proposed fix.
   Number the rows, so that the user can approve them by number.
3. **New pages**: each missing page, with its layer and its `lds new`
   kind. At most five lines. List the rest as open items.
4. **ADR choices**: for each ADR that the code departs from, the two
   options and what each one changes.
5. **Open items**: the code changes that you list and do not make, such
   as stale text in the code. Leave out this section when there are none.
6. **Questions**: only real ones, numbered.
7. **Approval**: one line. Tell the user that you edit pages only after
   the user approves, and only the approved fixes.

## Do not

- Do not edit a page before the user approves the proposal.
- Do not change the code to match a page unless the user asks for it.
- Do not edit the body of an accepted ADR.
- Do not write a fact that you do not know. Write a `TODO:` stub.
- Do not run a command that reaches the network to check a fact. Run a
  command that writes or deletes only in a copy of the project in a
  temporary folder.
- Do not run `lds survey` or `lds shape scan` in the project in this
  guide, even to show that a flag fails. Read `--help` instead.
