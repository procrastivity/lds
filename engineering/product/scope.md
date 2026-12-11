# Scope

11. **User-track templates: one template for each type, plus a README
    signpost.** They come from the rules in `migrate-to-two-track.md`.
    - `getting-started`, `guide` and `explanation`: headings and guidance.
      A missing fact is a `TODO:` stub, never an invented fact.
    - `reference`: a short narrative summary with no full flag or variable
      tables. It ends with `**Full detail**: [engineering/reference/<file>](…)`.
      The engineering reference stays the single source of truth.
    - `readme`: the root README signpost, with sections in this order:
      intro, Install, Quick Start, What you get, Documentation (links to
      both tracks), Development, License. The target is about 80 lines.
    - Each type has one template, with no alternatives, so `init` asks only
      whether to include the user track. `lds new guide "…"` and the others
      work like the engineering kinds.
    - `check` gives an advisory finding when a user reference page has no
      link into the engineering reference.
12. **Tooling tiers: dropped.** There is no tier question at `init`, and
    nothing is recorded. The two template options that never had a file,
    Structurizr DSL (architecture) and Doctest-style (behaviors), are also
    dropped. The setup guide keeps one short paragraph that lists optional
    tools: markdownlint, Vale and a Gherkin runner. `lds check` replaces the
    old Tier 3 link checker.
