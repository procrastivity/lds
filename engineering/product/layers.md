# The layers and their authority

## Layer names

LDS uses the folder name as the layer name, not a separate label. In
lds-old, a separate label drifted from its folder (see the
[comparison](comparison.md#fix-from-lds-old)). The names match the
adoptions, so the three adoptions need no renames.

| Layer | Folder |
| --- | --- |
| 1. Decisions | `engineering/decisions/` |
| 2. Product | `engineering/product/` (main page `vision.md`, also `glossary.md`, `comparison.md`, `roadmap.md`) |
| 3. Architecture | `engineering/architecture/` |
| 4. Specifications | `engineering/specs/` |
| 5. Reference | `engineering/reference/` |
| 6. Behaviors | `engineering/behaviors/` (a project can move it in `.lds/config.yaml`, for example to a root `features/` for a test runner) |
| 7. Implementation | `engineering/implementation/` |

"Vision" is no longer a layer name. It names the Product layer's main page.

The user track is the one exception to the rule, because its folders are
named for readers: `getting-started/` (Diátaxis tutorials), `guides/`
(how-to), `reference/` and `explanation/`. The track README gives the
Diátaxis term once. Everywhere else, LDS uses the folder name.

A type README exists only when its folder has a page or a subfolder, or
already has a README. `lds new` and `lds shape extract` create it with
the first page. `lds check --fix` removes an empty type folder only when
its README has a manifest entry, has no edits and has an empty index.

Each track can also have an `other/` folder. It is for files that fit no
layer and no user type and hold no lasting fact, such as a verification record
([ADR-0007](../decisions/0007-fallback-other-folders-in-both-tracks.md)).
It is a last choice. A file that code cites by name, by a rule number or by
an ID goes into the layers, and so does a file with a decision table. Only
its session-only lines go to `other/`.

An `other/` folder is not a layer, and it is not in the authority order.
No `other/` page is a live entry point for agents.
`lds check` applies no layer rule and no template rule to its pages. The
folder has a plain README index, and the README of the track links the
folder when it has pages.

## Authority order

The authority order covers all seven layers. Behaviors rank by a
condition, and the user track comes last. When two documents conflict,
the higher one wins, and the lower one is updated.

1. Decisions (accepted ADRs and their amendments). To change one, follow
   [Change an accepted ADR](../decisions/README.md#change-an-accepted-adr).
2. Behaviors, only when they run in CI and pass. When they do not run,
   they rank with Specifications.
3. Product
4. Architecture
5. Specifications
6. Reference
7. Implementation
8. The user track (`docs/`), below all of engineering. It is a derived
   view, so a conflict means the user page is wrong.

This fixes lds-old, which left out Architecture and put Behaviors 2nd in
one file and 6th in another. The skill applies the order. The CLI does
not need it. The layer numbers in the [layer names](#layer-names) table
are display order only.

## Evidence

- **Folders.** All three adoptions use `product/` for Vision and
  `engineering/behaviors/` for Behaviors. One adoption moved a root
  `features/` into the tree. One adoption's user track is
  `getting-started/`, `guides/`, `reference/` and `explanation/`, and an
  ADR in that adoption records it.
- **Behaviors is the weakest layer.** The three adoptions have 12, 2 and
  0 feature files.

## Related documents

- [Vision](vision.md): what LDS is, and the two tracks.
- [Comparison with lds-old and the old build](comparison.md): the naming
  drift and the authority order in lds-old.
