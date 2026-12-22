## Route the request

Load one entry guide:

- “Set up docs for this project” or broad “write docs”: `lds asset guide/setup.md`.
- Add a named page: `lds asset guide/create.md`.
- Sort existing Markdown into LDS layers: `lds asset guide/shape.md`.
- Update docs after a code change, or audit docs against the code: `lds asset guide/drift.md`.

Before create, shape or drift, use setup if `.lds/config.yaml` is absent. When it exists, setup follows its existing-project branch.

For check-only work, run `lds check` without loading these guides. Reading docs for unrelated code work does not itself call for LDS.

For unclear requests such as “improve the docs,” inspect context without writing. Ask one focused question if the task remains unclear. Do not use survey or scan to resolve ambiguity: both write state.

Load another guide only when the current guide needs its rules or reaches that stage.

## Preserve the boundaries

Follow the live guide's detailed steps:

- Setup: survey writes `.lds/survey/manifest.yaml`. Wait for proposal approval before init or documentation changes.
- Create: perform the requested page work without adding a setup approval step to a configured project.
- Drift: send the findings as one proposal. Wait for approval before page edits, and change code only when the user asks.
- Shape: scan writes the manifest. Wait for the user's manifest commit before extraction. Keep extraction and reshape commits separate, and complete the guide's checks before close deletes sources.

Loading this skill or a guide does not approve later writes.
