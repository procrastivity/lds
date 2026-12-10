# Engineering documentation

This folder holds the design documents of this project. Engineers and
maintainers read them to learn what the project does, how it works, and
why. Each layer has its own folder, and the README in each folder lists
its pages.

## Layers

- [Decisions](decisions/)
- [Product](product/)
- [Architecture](architecture/)
- [Specs](specs/)
- [Reference](reference/)
- [Implementation](implementation/)

## Authority order

When two documents conflict, the higher one wins. Change the lower one
to agree with it.

1. Decisions: the accepted ADRs. To change one, write a new ADR that
   supersedes it.
2. Behaviors, but only when they run in CI and pass. When they do not
   run, they rank with Specs.
3. Product
4. Architecture
5. Specs
6. Reference
7. Implementation
8. The user track, below all of engineering. It is a view of these
   documents, so in a conflict the user page is wrong.
