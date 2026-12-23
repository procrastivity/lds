# lds guide: set up docs

Use this guide when the user asks to set up docs or write docs for a
project. The project can have no `.lds/` folder yet. lds does the
mechanics. You decide the dispositions, and the user approves them.

## Steps

When `.lds/config.yaml` exists, the project is set up. Leave out the
init choices and step 6, and follow the next step of `lds survey`.
When the survey says nothing to do, write the requested pages with
`lds asset guide/create.md`.

1. Run `lds survey` from the project root. Add `--untracked` for docs
   that git does not track yet. It lists the Markdown files, suggests a
   kind for each, and finds the files that cite each one. It writes only
   `.lds/survey/manifest.yaml`, and it needs a git work tree.
2. Read each file that waits for a disposition, and the lines that cite
   each `cited` file. Read the README and the code layout. Search the
   code, the config and CI for the IDs and the numbered steps that a
   source defines. When you find any, plan `aliases` (see
   `lds asset guide/shape.md`).
3. Set a disposition for each of these files in the survey state. Edit
   only `disposition`, `track` and `note`. Quote a `note` that holds a
   colon or a `#`. The `track` field is only for `move-other`:
   ```yaml
   docs/handoffs/2026-11.md:
     kind: doc
     disposition: move-other
     track: engineering
   ```
   - `shape`: the file holds facts for the layers or the user types.
     For a file that also holds lines with no lasting fact, set `shape`,
     and give those lines one entry under
     `<track root>/other/<slug>.md` in the shape manifest.
   - `move-other`: a last choice (ADR-0007). Read the whole file first.
     Use it only when the file holds no lasting fact, such as a
     handoff note. A file that code cites by name, by a rule
     number or by an ID, or that holds a decision table, gets `shape`.
     Set `track` to `engineering` or `user`.
   - `stay`: the file must stay where it is. These files stay:
     - the root README
     - a runtime asset that code embeds
     - a file that is already in a layer or type folder
     - a path that a tool, a harness or an outside contract fixes, such
       as `AGENTS.md` or toolsmith `evidence/` records

     When a file fits both `move-other` and `stay`, it stays.
     A `stay` file in the user track root gets a generated link when
     `init` creates the track README. For an existing README, use
     `lds template update <user root>/README.md` to add or refresh those
     links. An override needs `{{stay}}`. The update refuses hand edits
     without `--force`.
   - `ignore`: the file is not documentation.
   When the survey marks a file `changed`, or says that its kind changed
   to `lds-page`, check its disposition. Then remove `changed: true`.
4. Send the one proposal message (see below). Stop. Do not run
   `lds init` or change a doc before the user approves.
5. When the user changes the proposal, update the survey state, and send
   the message again for the parts that changed.
6. After approval, commit the survey state. Then run `lds init` with the
   approved choices, and commit the files that it writes.
   - `lds init` writes the config once and never changes it.
   - It records each existing README. When it warns that a README matches
     no render, ask the user before you run `lds template update --force`.
   - It warns about Markdown files in the user root. Ignore a warning
     only for a file that has a disposition in the survey state. For
     any other file, run `lds survey --untracked` again.
   - It writes `.lds/.gitignore` with the line `updates/`. Commit that
     file. Never commit `.lds/updates/`: its recovery bundles are local.
7. Run `lds survey` again. It records the pages that init wrote, so
   commit the survey state. Follow its next step. For the `shape` and
   `move-other` files, follow `lds asset guide/shape.md`.
   - Run `lds shape scan` with no path. The shape route has its own
     stop: the user commits the shape manifest.
   - After `lds shape extract`, do the reshape commit first, even when
     the survey names `lds shape close`.
   - After close, run `lds survey`, then `lds init` again. Init writes
     a track README that close deleted.
8. Write the first pages that no source holds. Follow
   `lds asset guide/create.md`. Write the facts of the root README that
   belong in a layer into these pages by hand. Then trim the README.
   - Check each README fact against the code before you move it or keep
     it. Use the source, the config, CI or `--help` output. When the code
     disagrees, write a `TODO:` in place of the fact, and tell the user.
   - Keep each fact in one place. The README keeps it, or a page keeps
     it and the README links to that page.
   - Before you commit the trim, compare the old README with the pages,
     sentence by sentence. Put each dropped fact on its page. Leave a
     fact out only when another repository owns it, and tell the user.
   - Install and setup stay in the README. Install detail, such as
     version pins or other channels, stays there or goes to a user page.
   - Build, release and config facts that last go to `reference`. A
     short contributor "Develop" block can stay whole in the README
     instead. Release facts stay in the README when the release page test
     calls for no page, or when the user refuses the page.

   When you stop before the trim, list each remaining README section and
   its target page in the final message.
9. Commit the pages and the README trim. The survey lists files with
   `git ls-files`, so it does not see an untracked page. Then run
   `lds survey` and `lds check` again. Stop when the survey says
   "nothing to do" and `lds check` has no error. Commit each fix, and
   `.lds/survey/manifest.yaml` when it changed.
   - When `lds check` gives `state.updates-not-ignored` or
     `state.updates-tracked`, do what its message says, and commit.

## The proposal message

Send one message with these sections, in this order. Keep it short
enough to approve in one reply. Group files that share a disposition.

1. **What I found**: the file count, the kinds, and one line on what
   the project is.
2. **Proposed dispositions**: a table with the file or group, the
   disposition, the target (a layer, a user type or the `other/`
   folder of a track) and a short reason.
3. **lds init choices**: the engineering root, the user root, and each
   layer that is on, off or on another template. Name the default. Read
   `lds init --help`. An existing `docs/` can hold engineering material,
   so read it before you choose it as the user root. Propose a layer
   off only with a reason that the user can check. When you are not
   sure, ask.
4. **First pages**: the pages that no source holds, and that you write
   from the code. At most five lines. When the project publishes
   something, such as a release, a package or an image, apply the release
   page test in `lds asset guide/create.md`. When the test calls for a
   page, list the page here with its sign and its facts.
5. **Questions**: only real ones, numbered (see below).
6. **Approval**: one line. Tell the user that you run `lds init` and the
   shape route only after the user approves.

## The questions

Ask about each of these, when it applies:

- **Authority outside the repository.** Ask whether a tracker, a wiki or
  a team owns a decision or a rule. Never take a fact from repository
  metadata, such as a remote or a host name. When the project keeps a
  tracker in the repository folder, search it for the paths that you
  move, and name the hits in the proposal.
- **Sensitive facts.** Ask whether a file holds a name, an internal host,
  a customer or a secret. Ask where such a fact must go, or if it must
  stay out of the docs.
- **Cited files.** A move changes the code, config or CI that names the
  file. When the file holds layer facts, recommend `shape`, with the
  citation edits as its cost, and offer `stay` as the fallback. A file
  that code embeds is a runtime asset: set it to `stay`. An edit to it
  is a product change that ships in the next release, so tell the user.
  When the target folder is split across layers, the new pointer names
  the engineering root or its index.

## Do not

- Do not run `lds init` before the user approves the proposal.
- Do not write a fact that you do not know. Write a `TODO:` stub.
- Do not delete the root README. Trim it only as step 8 says.
