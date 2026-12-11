# Roadmap

- **Harnesses.** xcind and bizapps use Claude Code only. xmr supports
  Claude Code, Pi and OpenCode.

9. **Harnesses: Claude Code first. Pi and OpenCode follow early.**
   - The first release projects the skill into Claude Code only, the one
     harness in the toolsmith skeleton.
   - Port the `pi` and `opencode` packages from `xmr/internal/harness/` as
     an early follow-up, after `init`, `check` and `new` work and the
     skill's router has settled. Each port is a registry row plus a
     projection package (toolsmith C4.2).
