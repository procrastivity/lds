# ADR-0001: Restart LDS in a new repository, with judgment in a skill and mechanics in the CLI

**Status**: accepted

**Date**: 2026-12-07

## Context

LDS is a documentation methodology first. The original project,
`~/Code/lds-old` (`simensen/lds-old`), is about 14k lines of agent
instructions and 16 templates. The old build, now
`procrastivity/lds-abandoned`, is about 15k lines of Go. Almost none of the
methodology reached it. Its effort went into safety ceremony: typed
digests, consent prompts, evidence records, a provider, and reconcile. The
[vision](../product/vision.md) compares the two in full.

A dogfood on xmr confirmed this. The useful output was four boilerplate
files and a link check. Every write needed the user's terminal. Sorting
xmr's existing docs was all hand work.

lds-old has its own problem: too much prose. The model did mechanical
work. For example, `install.md` is 2780 lines, and it needs a `/clear`
between sessions. Its maintenance workflows are copied into each project,
and the copies drift from the distribution.

## Decision

Start LDS again in a new repository, `procrastivity/lds` (`~/Code/lds`).

- The old build is renamed to `procrastivity/lds-abandoned`
  (`~/Code/lds-abandoned`). Do not continue it, and do not queue the 15
  issues in its `NEW-PLAN.md`.
- Use the old build only for lessons, and for the logic of the link and
  heading-anchor checker behind `lds review`. Port that logic, and leave
  the rest.
- Generate the new repository with `toolsmith new`. Do not copy the old
  chassis.

Split the work by kind:

- **The projected skill does judgment.** It has one router and these
  modes: setup, shape, create, drift, refine and accuracy. Each mode's
  guide is loaded with `lds asset guide/<mode>.md`. `lds install <harness>`
  projects one `lds` skill. No workflow copies go into projects.
- **The CLI does mechanics.** It writes the config and scaffolds the
  tracks (`init`), renders pages from templates (`new`), checks the docs
  (`check`), resolves assets (`asset`), exports and updates templates, and
  runs the shape route's mechanical steps. It also has the standard
  toolsmith verbs: install, uninstall, doctor, manifest and version.

Keep these lessons from the old build:

- No model provider in the CLI. The harness model does all judgment work.
- No reconcile.
- Git is the review boundary. No digests, no typed confirmations, and no
  terminal requirement. Agents and CI can run every command.
- Writes create files. Mechanical edits, such as adding an index link, are
  allowed. lds never replaces a page's content, except through the
  explicit template-update verb.

lds is documented with LDS from its first documents commit.

## Consequences

- The CLI carries the mechanics that lds-old asked the model to do, so the
  agent instructions stay short.
- Agents and CI can run every command, because git, not a prompt, is the
  review boundary.
- A project gets one skill, and it loads guides at the time of use. `check`
  reports old `engineering/maintenance/{audit,refine,sync,update}.md`
  copies as replaced by the skill.
- This repository is the first test case. `check` runs in CI on lds's own
  docs when it exists, and `lds init` must report "already current" on
  this repository when `init` exists.
- The [restart brief](../implementation/restart-brief.md) holds the
  decisions that are not yet ADRs. The shape route's first fixture is that
  brief. Shaping it produces ADRs 0002 onward and retires the brief.
