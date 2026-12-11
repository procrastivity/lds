# ADR-0003: Find the project root by walking up to .lds/

   - **Project root: walk up to the nearest `.lds/`.** `--project-root`
     overrides it. This deviates from toolsmith C5.5, which says a tool
     "MUST NOT infer a root from cwd, Git metadata, or environment". Record
     the deviation in an lds ADR, and file the follow-up in
     "What happens to the old pieces".

- toolsmith: add `~/Code/toolsmith/feedback/lds.md`, item 1: "Allow a
  marker-file project root. A tool MAY take the root from the nearest
  ancestor that contains `.<tool>/`, and `--project-root` overrides it."
  This relaxes C5.5, so it needs a toolsmith DECISIONS.md entry first.
  Write the file when the lds repository exists.
