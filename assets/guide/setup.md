# lds guide: set up docs

Use this guide when the user asks to set up docs or write docs for a
project. The project can have no `.lds/` folder yet. lds does the
mechanics. You decide the dispositions and the questions, and the user
approves them.

## Steps

1. Run `lds survey`. It lists the Markdown files, suggests a kind for
   each, and finds the files that code or config cite. It writes only
   `.lds/survey/manifest.yaml`. It needs a git work tree.
2. Read each file that waits for a disposition. Read the lines that
   cite each `cited` file. Read the README and the code layout, so that
   you know what the project is.
3. Set a disposition for each of these files in the survey state. Edit
   `disposition`, `track` and `note`. Do not edit the other fields.
   - `shape`: the file holds facts for the layers or the user types.
   - `move-other`: the file is useful, but it holds no lasting fact to
     sort, such as a handoff note or a journal. Set `track` to
     `engineering` or `user`.
   - `stay`: the file must stay where it is, such as a runtime asset
     that code embeds.
   - `ignore`: the file is not documentation.
   One file can hold both: shape its useful sections, and move the rest.
4. Send the one proposal message (see below). Stop. Do not run
   `lds init` or change a doc before the user approves.
5. When the user changes the proposal, update the survey state, and send
   the message again. Send it only for the parts that changed.
6. After approval, commit the survey state. Then run `lds init` with the
   approved choices. Commit the files that it writes. It warns about each
   Markdown file in the user root that the survey already covers. Ignore
   those warnings.
7. Run `lds survey` again. Follow its next step. For the `shape` and
   `move-other` files, follow `lds asset guide/shape.md`: run
   `lds shape scan` with no path, and continue to `lds shape close`.
8. Write the first pages that no source holds. Follow
   `lds asset guide/create.md` for each page.
9. Run `lds survey` and `lds check` again. Stop when the survey says
   "nothing to do" and `lds check` has no error.

## The proposal message

Send one message with these sections, in this order. Keep it short
enough to approve in one reply. Group files that share a disposition.

1. **What I found**: the file count, the kinds, and one line on what
   the project is.
2. **Proposed dispositions**: a table with the file or group, the
   disposition, the target (a layer, a user type or the `other/` track)
   and a short reason. The survey lists only Markdown files, so the
   table has no other file.
3. **lds init choices**: the engineering root, the user root, and each
   layer that is on, off or on another template. Name the default. Read
   `lds init --help` for the layers and the templates. Propose a layer
   off only with a reason that the user can check. When you are not
   sure, ask.
4. **First pages**: the pages that no source holds, and that you write
   from the code. At most five lines.
5. **Questions**: only real ones, numbered (see below).
6. **Approval**: one line. Tell the user that you run `lds init` and the
   shape route only after the user approves.

## The questions

Ask about each of these, when it applies:

- **Authority outside the repository.** Ask whether a tracker, a wiki or
  a team owns a decision or a rule. Never take a fact from repository
  metadata, such as a remote or a host name.
- **Sensitive facts.** Ask whether a file holds a name, an internal host,
  a customer or a secret. Ask where such a fact must go, or if it must
  stay out of the docs.
- **Cited files.** When code, config or CI names the path of a file, a
  move or an edit changes that other file. Ask before you change it.
  A file that code embeds is a runtime asset. Set it to `stay`.

## Do not

- Do not run `lds init` before the user approves the proposal.
- Do not write a fact that you do not know. Write a `TODO:` stub.
- Do not delete the root README. Trim it in the reshape pass.
