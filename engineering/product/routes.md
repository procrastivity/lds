# The fresh and shape routes

LDS has two entry routes: **fresh** (scaffold, then write) and **shape**
(classify existing docs into the layers).

## Default route: shape, with a shared `init`

LDS makes shape the default route, not fresh. The
[evidence](#evidence) below records the adoptions behind this choice.

- `init` always records the selections and scaffolds the tracks.
- The routes differ only in what comes next:
  - fresh writes pages.
  - shape classifies the existing docs into a manifest and extracts them.
- When the skill finds Markdown outside the tracks, it proposes the shape
  route, and the user can decline.

## The mixed route, after a survey

Most projects need both routes. The skill shapes the existing design docs,
and it writes the product, architecture and reference pages fresh from
the code. The [survey](../specs/survey.md) comes first, before `init`:

1. `lds survey` lists the Markdown files, suggests a kind for each, and
   finds the files that code and config cite.
2. The skill proposes the init choices, a disposition for each file and
   the first pages, in one message. The user approves the proposal.
3. `lds init` records the selections.
4. The shape route sorts the `shape` files, and moves the `move-other`
   files into the `other/` folders
   ([ADR-0007](../decisions/0007-fallback-other-folders-in-both-tracks.md)).
5. The fresh route writes the pages that no source holds.
- The shape route ends with a close-out step (see the close-out evidence
  below). The [shape route spec](../specs/shape-route.md) tells how the
  route works.

## Evidence

- **Routes.** Two adoptions shaped their existing docs. A third adoption
  generated its docs fresh from the canon and code of one of these two. A
  test project got a fresh skeleton next to its existing docs, and nobody
  sorted those docs.
- **Mixed route.** A survey of six test projects found that each one
  needs the mixed route. In each of them, `docs/` already holds design
  records, not user docs. Each one has Markdown that is not documentation,
  such as embedded runtime assets and tool state. In five of them, code or
  config cites a doc path or a decision ID.
- **Shape needs a close-out.** After its shape, one adoption renumbered its
  ADRs, normalized them to the template and set them to accepted. It also
  stripped the "Migrated from" comments from 71 docs, and deleted the
  migration scaffolding.

## Related documents

- [Vision](vision.md): what LDS is, and why the project restarted.
- [The shape route](../specs/shape-route.md): the manifest format and the
  shape verbs.
- [The survey](../specs/survey.md): the first step of the mixed route.
- [ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md):
  the rules for the reviewed manifest and the mechanical extract.
