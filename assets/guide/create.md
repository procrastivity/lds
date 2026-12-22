# lds guide: create a page

Use this guide when you add a page to a project that has a `.lds/`
folder. lds does the mechanics. You decide where each fact goes and
what the page says.

## Steps

1. Classify the fact. Find the one layer where it belongs (see the
   table below). Each fact has one canonical place. Other pages link to
   that place, and they do not copy the fact. For a choice, apply the
   ADR test below.
2. Look for conflicts. Read the pages that already cover the topic, in
   the authority order below.
   - When the new fact conflicts with a higher page, stop and ask the
     user.
   - When it conflicts with a lower page, the lower page is wrong.
     Update it in the same change.
   - When it changes an accepted decision, follow the ADR change policy
     below.
3. Make the page with `lds new <kind> "<title>"`. `lds new --help` is the
   authority for the kinds, their folders and their templates.
   - `--template <name>` selects another template of the same layer.
   - `--slug <slug>` sets the file name when the title does not give the
     name that you want.
4. Fill the page. Replace each guidance comment with content, then
   remove the comment. In Markdown, a guidance comment is
   `<!-- lds: … -->`. In a `.feature` file, it is a `# lds:` line.
   - The sections of a template are guidance, in every layer. Remove a
     section that does not apply.
   - Keep the parts that `lds check` reads, such as the `**Status**:`
     line of an ADR and the links to appendices. When the project uses
     the `reference` layer, a user reference page also keeps its link
     into that layer.
   - Keep a section when its guidance comment says to keep it, such as
     `## Amendments` of an ADR.
5. Write only the facts that you know. When a fact is missing, write a
   `TODO:` stub. Do not invent a fact.
6. Cross-link. Link the new page to the pages that it depends on, for
   example a spec to its ADRs. Link the related pages back to it.
7. Update the related pages. Remove each copy of a fact that now has its
   canonical place in the new page, and link to the page.
8. When a page holds long material, move it to an appendix with
   `lds new appendix <page> "<title>"`. Examples are a long code block, a
   long table or a full error catalog. An ADR never takes an appendix.
9. Run `lds check`. Fix every error before you commit.
10. Commit every file that `lds new` changes. It records the page in
    `.lds/manifest.yaml` and can update a README index. Commit the
    manifest with the page.

## Layers

| Folder | What it holds |
| --- | --- |
| `decisions` | Choices that pass the ADR test: one ADR for each choice |
| `product` | The goals, the users, the concepts and the scope |
| `architecture` | The parts of the system and how they connect |
| `specs` | How a feature works: states, flows, schemas, edge cases |
| `reference` | Current lookup material: commands, options, config keys, error codes, and how the project builds and releases |
| `behaviors` | Scenarios that a test tool can run, as `.feature` files |
| `implementation` | Short-lived pages: the tech stack, the first build setup, plans and work notes |

The user track is for the readers of the product. Its folders are
`getting-started` (tutorials), `guides` (how-to), `reference` and
`explanation`. A user page shows engineering facts in a form for
readers. It never holds the only copy of a fact, with one exception. The
install detail for users can be only on a user page.

A table of plans, such as the planned commands of an intake sheet, is not
current lookup material. It goes to `product` or `implementation`, or to
`other/` when it is history.

Put each user page in one of the four type folders. A page directly in
the user track root gets no index line, so `lds check` reports
`index.page-unlinked`. When the page must stay in the root, link it from
the user track README by hand.

## Is it an ADR?

Most choices are not ADRs. Write an ADR only when at least one of these
is true, and name the fact that makes it true:

- The choice is expensive to reverse. Name the cost. For example, each
  project must migrate its files, or stored data must change form.
- The choice sets a rule that parts outside its own feature must obey.
  Name the rule and the parts. A rule for one verb, flag or file is a
  fact of its spec.
- The choice breaks from a norm, a standard or a contract. Name it.
- A later reader will question the choice. Name the option that it
  rejects, and the reason.

Two or more options are not enough. When a choice fails the test, write
it on the page for its subject: a spec, a product page, the roadmap or
an implementation page. Give the reason in one line, such as "We use X,
not Y, because …". Such a choice can change without a new ADR.

These are not ADRs, even when the source calls them decisions:

- A feature, a verb, a flag or a config key, and how it works. It goes
  to a spec or to the reference.
- A fix for a bug, or a correction of a value.
- An error code or a message under a rule that already exists.
- A scope list, a plan, a rollout or a cutover. It goes to the product,
  to the roadmap or to an implementation page. When it is done, it is
  history.
- A change to an accepted ADR that the ADR change policy below makes an
  amendment. It goes under `## Amendments` of that ADR. An entry that
  only amends another entry is not a new ADR.

An entry can fail the test and still change an ADR that passes. For
example, a feature entry adds a verb group to a naming rule. Send the
entry to the page of its subject. Then record the change on the ADR,
by the ADR change policy below. In an amendment, say what changed, and
link the subject page. Without this record, the ADR does not show that a
later choice changed it.

A heading such as "Decisions" or "Decided", or the words "we decided",
does not make an ADR. The name of the owner who decided does not make an
ADR. Apply the test to each choice. Read the whole item, not its
heading.

These facts alone do not show that a choice passes. A careful decision
log has them for almost every entry:

- An owner made the choice.
- A later entry amends or extends it.
- Code comments or a test cite its ID.

A row of a decision table gets the same test. A row that fails goes to
the page of its subject. Expect most rows of a long log to fail. When
every row passes, apply the test again, with care.

An ADR whose decision fits in one line, with no rejected option and no
consequence to write, is a sign that the choice fails. Write it on the
page of its subject.

A long ADR that holds field tables, flows or option lists is a spec in
disguise. Keep the choice and its reasons in the ADR. Move the tables and
flows to a spec, and link it.

## Authority order

When two pages conflict, the higher page is correct. Update the lower
page.

1. `decisions`: the accepted ADRs and their amendments
2. `behaviors`, when they run in CI and pass. When they do not run,
   they rank with `specs`.
3. `product`
4. `architecture`
5. `specs`
6. `reference`
7. `implementation`
8. The user track

## ADR change policy

These are the status values that `lds check` accepts:

- `proposed`: under discussion, not yet accepted
- `accepted`: in effect
- `rejected`: considered, but not chosen
- `deprecated`: no longer recommended
- `superseded by [ADR-NNNN](NNNN-slug.md)`: the linked ADR replaces it

Do not edit the body of an accepted ADR. The decisions README of the
project gives the rules, in its section "Change an accepted ADR". The
file is `README.md` in the decisions folder. Read the section before you
change an accepted ADR. It holds the test that selects an amendment or a
new ADR. The same README tells how to write an amendment, and which
edits need neither.

When the README has no such section, read the rules with
`lds asset templates/readme-decisions.md`, and tell the user. That
command prints a project override when there is one. When the output has
no such section either, stop and ask the user.

- **Amend** when the test selects an amendment. Add it at the end of
  `## Amendments` in the ADR.
- **Supersede** when the test selects a new ADR. Make a new ADR that
  says `Supersedes [ADR-NNNN](…)`. In the same commit, set the status of
  the old ADR to `superseded by [ADR-NNNN](…)`.
- **Extend** when the decision applies to a new area and stays valid.
  Make a new ADR that says `Extends [ADR-NNNN](…)`. The old ADR stays
  `accepted`.

When a new ADR changes only one part of an older ADR, follow the rule for
that case in the same README section.

Start each amendment with these lines:

```markdown
### YYYY-MM-DD - Short title

**Author**: Name · **Approved by**: Name
```

The author is the person who wrote the amendment, or who asked you to
write it. The approver is a person on the Decision-Makers line of the
ADR. Do not invent an author or an approver. When you do not know a name,
ask the user, or write `TODO:` in its place.

When you write an ADR for a past choice, take its date from the entry
text, or from `git log -S '<text>'`. Write `TODO:` only when both give
none.

ADR numbers are permanent. `lds new decision` gives the next number
after the highest one. Never use a number again, and never renumber an
ADR. A gap in the numbers stays a gap.

## Does the project need a release page?

lds does not check for a release page. You decide, in two steps.

First, look for signs that the project publishes something:

- version tags, such as `v1.2.0`
- a CI workflow or a script that makes a release
- a release tool config, such as `.goreleaser.yaml`
- an install script that downloads a published build
- published packages, images or binaries

A sign alone is not enough. Next, look for release facts that no
document holds in full, or that fill a section of the root README:

- the steps to make a release, and who or what does each one
- the tags, branches or channels, and what each one gives
- the variables and the platforms of an install script
- what stays available, and what a later release deletes

When you find a sign and such facts, propose a release page to the user.
Name the sign and the facts. The user can accept it, refuse it or name
another place. When one line in the root README tells it all, do not
propose a page.

The page goes to `reference`, not to `implementation`, because its facts
last. Add a section for each group of release facts, such as the release
steps. The install commands for users stay in the root README or on a
user page.

## Usual page names

Some pages have a usual file name. Pass that name with `--slug`. The
paths are in the engineering track.

| Page | Command |
| --- | --- |
| `product/vision.md` | `lds new product "<Name> vision" --slug vision` |
| `product/comparison.md` | `lds new comparison "<Name> compared" --slug comparison` |
| `product/roadmap.md` | `lds new roadmap "<Name> roadmap" --slug roadmap` |
| `architecture/overview.md` | `lds new architecture "<Name> overview" --slug overview` |
| `reference/cli.md` | `lds new reference "<Name> CLI" --slug cli --template reference-cli` |
| `reference/configuration.md` | `lds new reference "<Name> configuration" --slug configuration --template reference-config` |
| `reference/appendices/cli/errors.md` | `lds new appendix engineering/reference/cli.md "Error catalog" --slug errors` |
| `reference/releases.md` | `lds new reference "Releases" --slug releases` |
| `implementation/tech-stack.md` | `lds new implementation "Tech stack" --slug tech-stack` |
| `implementation/<topic>-plan.md` | `lds new implementation "<Topic> plan" --template implementation-plan` |
