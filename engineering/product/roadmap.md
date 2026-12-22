# Roadmap

**Date**: 2026-12-10

This page records the planned order of work for the agent harnesses that
LDS supports.

---

## Current Status

**Status**: the verbs in `lds --help` exist. They include `init`,
`check`, `new`, `survey`, the `shape` verbs, the `asset` verbs and
`template update`. `lds install` projects the skill into Claude Code
only.

---

## Planned Enhancements

### Near-Term

LDS supports Claude Code first, not all three harnesses at once, because
Claude Code is the one harness in the toolsmith skeleton. The first release
projects the skill into Claude Code only. Pi and OpenCode follow early.

1. **Pi and OpenCode harnesses**
- Description: port the `pi` and `opencode` harness packages from a test
  project as an early follow-up. Each port is a registry row plus a
  projection package (toolsmith C4.2).
- Status: Planned. Nobody has started the work.
- Depends on: `init`, `check` and `new` work (they exist now), and the
  skill's router has settled.

---

## Evidence

**Harnesses.** Two adoptions use Claude Code only. A test project supports
Claude Code, Pi and OpenCode.

---

## Related Documents

- [ADR-0005](../decisions/0005-one-skill-no-project-copies.md): the one
  projected skill, and its rule that the skill names no harness feature.
- [Vision](vision.md): what LDS is, and why the project restarted.
