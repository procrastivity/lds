# The fresh and shape routes

- **Routes.** scind and bizapps were shaped from existing docs. xcind was
  generated fresh from scind's canon and code. xmr got a fresh skeleton next
  to its existing docs, and nothing was sorted.
- **Shape needs a close-out.** bizapps (`43c70bc`) renumbered its ADRs,
  normalized them to the template, set them to accepted, stripped the
  "Migrated from" comments from 71 docs, and deleted the migration scaffolding.

1. **Default route: shape, with a shared `init`.** `init` always records the
   selections and scaffolds the tracks. The routes differ only in what comes
   next: fresh writes pages; shape classifies the existing docs into a
   manifest and extracts them. When the skill finds Markdown outside the
   tracks, it proposes the shape route, and the user can decline. The shape
   route ends with a close-out step (see the bizapps evidence).
