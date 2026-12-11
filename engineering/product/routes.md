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
- The shape route ends with a close-out step (see the close-out evidence
  below). The [shape route spec](../specs/shape-route.md) tells how the
  route works.

## Evidence

- **Routes.** Two adoptions shaped their existing docs. A third adoption
  generated its docs fresh from the canon and code of one of these two. A
  test project got a fresh skeleton next to its existing docs, and nobody
  sorted those docs.
- **Shape needs a close-out.** After its shape, one adoption renumbered its
  ADRs, normalized them to the template and set them to accepted. It also
  stripped the "Migrated from" comments from 71 docs, and deleted the
  migration scaffolding.

## Related documents

- [Vision](vision.md): what LDS is, and why the project restarted.
- [The shape route](../specs/shape-route.md): the manifest format and the
  shape verbs.
- [ADR-0004](../decisions/0004-reviewed-manifest-and-mechanical-extract.md):
  the rules for the reviewed manifest and the mechanical extract.
