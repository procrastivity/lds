# Vision

## What LDS is

LDS gives a project documentation in two tracks:
- `engineering/`: the design of record, in up to seven layers.
- `docs/`: user documentation in the four Diátaxis types.

LDS helps a project **get there** (start fresh, or shape existing docs into
the layers) and **stay there** (create pages correctly, maintain them, and
check them).

## Why LDS was restarted

LDS is a documentation **methodology** first. The original project,
`~/Code/lds-old` (`simensen/lds-old`), is about 14k lines of agent
instructions and 16 templates. The old build, `procrastivity/lds-abandoned`, is
about 15k lines of Go. Almost none of the methodology reached it. Its source
map lists lds-old as "historical templates and workflows to evaluate, not
automatically import". From what we found, that evaluation never happened.
The effort went into safety ceremony: typed digests, consent prompts,
evidence records, a provider, and reconcile.

| lds-old has | Old build |
| --- | --- |
| Seven layers with purpose, stability, audience and an authority order (an ADR wins a conflict) | Layer names only, in its own docs |
| Template choice for each layer at install | 4 fixed adoption templates |
| Two install modes: fresh, and migration (shape existing docs) | Create-only, and it refuses legacy layouts |
| Migration as analyze → human review of a manifest → mechanical extraction, with hashes, "preserve, don't summarize", line-count parity and confidence routing | Nothing |
| `create.md`: classify, check conflicts, pick a template, number, cross-link | Nothing |
| Maintenance workflows: update, sync, refine, audit | A digest-gated update pipeline, with no drift or audit logic |
| Two-track migration: Diátaxis scaffold, reshape existing material, `TODO:` stubs, README signpost, accuracy pass | `docs/README.md` and one usage page |

### The xmr dogfood

A dogfood on xmr confirmed this (branch `docs/adopt-lds` in `~/Code/xmr`;
commits `ccf36b9`, `23ba7c3` and `a53ab36`). The useful output was four
boilerplate files and a link check. Every write needed the user's terminal.
Sorting xmr's existing docs, which is the job lds-old's migration mode was
for, was all hand work. Nothing said what an ADR should look like.

## The decision

[ADR-0001](../decisions/0001-restart-lds.md) records the restart in a new
repository and the split between the skill (judgment) and the CLI
(mechanics).
