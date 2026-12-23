# Appendices

**Date**: 2026-12-09

**Status**: accepted

---

## Overview

Appendices stay a convention that the CLI supports, with advisory
thresholds.

All three surveyed adoptions use `<layer>/appendices/<doc>/` (see the
[methodology sources](../implementation/methodology-sources.md)).

**Related Documents**:

- [ADR-0005](../decisions/0005-one-skill-no-project-copies.md): the
  projected skill and its refine mode.
- [The skill and the CLI](../architecture/skill-and-cli.md): `lds new`
  and `lds check` among the other verbs.

---

## Behavior

### Layout

The layout stays the same: `<layer>/appendices/<page-basename>/<name>.md`.
ADRs never take appendices.

### Make an appendix

**`lds new appendix <page> <title>`** creates the file with one parent
line (`> **Parent**: [Page](../../page.md)`) and adds a link to it in the
parent page. The old duplicate footer goes.

### Check the structure

An appendix needs an existing parent, and the parent must link to it. An
unlinked appendix is an orphan.

### Advisory size thresholds

`check` reports these blocks in a main page as "consider an appendix":

- a code block of 50 lines or more
- a table of 20 rows or more
- a list of 10 items or more

These findings never fail the run. The three numbers are in
[`.lds/config.yaml`](../reference/config.md#thresholds).

### Patterns that always go to an appendix

The "always appendix" pattern rules (complete files, error catalogs,
shell scripts) become guidance in the refine mode, not CLI rules.
