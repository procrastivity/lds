# Scope

## User-track templates

LDS ships one template for each user-track type, plus a README signpost.
The templates come from the rules in lds-old's `migrate-to-two-track.md`.

- `getting-started`, `guide` and `explanation`: headings and guidance.
  A missing fact is a `TODO:` stub, never an invented fact.
- `reference`: a short narrative summary with no full flag or variable
  tables. It ends with `**Full detail**: [engineering/reference/<file>](…)`.
  The engineering reference stays the single source of truth.
- `readme`: the root README signpost, with sections in this order:
  intro, Install, Quick Start, What you get, Documentation (links to
  both tracks), Development, License. The target is about 80 lines.

LDS gives each type one template, not a choice of alternatives, so `init`
asks only whether to include the user track. `lds new guide "…"` and the
others work like the engineering kinds.

`check` gives an advisory finding when a user reference page has no link
into the engineering reference.

## Non-goals

- **Tooling tiers**: LDS dropped them. There is no tier question at
  `init`, and nothing is recorded. The setup guide keeps one short
  paragraph that lists optional tools: markdownlint, Vale and a Gherkin
  runner. `lds check` replaces the old Tier 3 link checker.
- **Structurizr DSL (architecture) and Doctest-style (behaviors)
  templates**: LDS dropped these two template options, because they never
  had a file.

## Related documents

- [Comparison with lds-old and the old build](comparison.md): the user
  track and the tooling tiers in lds-old.
- [The layers and their authority](layers.md): the user-track folders.
