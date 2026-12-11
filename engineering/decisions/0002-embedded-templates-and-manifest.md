# ADR-0002: Embedded templates, a checked-in project folder and a template manifest

2. **Selections and templates: embedded templates, a checked-in project
   folder, and a manifest that keeps three-way updates possible.**
   - **Embedded and resolved just-in-time.** Templates ship in the binary.
     `lds new` and an `asset <path>` verb (modelled on
     `xmr plumbing asset <path>`) resolve each template at the time of use:
     project (`.lds/assets/templates/…`), then user
     (`$XDG_CONFIG_HOME/lds/templates/…`), then share, then embedded. This
     is the toolsmith C5.1 and C5.5 chain.
   - **Project folder `.lds/`, checked in.** It holds the config (the track
     roots, and each layer's template or `skip`), the project overrides
     under `assets/`, and the project manifest. The user level has its own
     manifest.

   - **Export.** An export verb (name not chosen) writes a default template
     to the project or user level as raw bytes. Export never substitutes
     placeholders, so the recorded hash is the template's own hash.
   - **Manifest entries.** Each file that lds exports or renders gets an
     entry. Rendered files are the scaffold files from `init` and **every
     page from `lds new`**:

     ```yaml
     path: engineering/decisions/0007-use-sqlite.md
     asset: templates/adr-madr-minimal.md
     template: sha256:…   # the raw template, found in the embedded history
     vars: {number: "0007", title: "Use SQLite", date: "2026-12-07"}
     rendered: sha256:…   # quick test for "unmodified"
     ```

     For exports, `vars` is empty and `rendered` equals `template`.
   - **Exact merge base, with no copies.** The binary embeds every released
     version of each template, addressed by sha256. The base of a file is
     `render(template_by_hash, vars)`. The new version is
     `render(new_template, vars)`. Rendering must be plain, deterministic
     `{{name}}` substitution, with no functions, clock or environment. A
     date is a recorded variable.
   - **Updates.** When a file still matches its `rendered` hash, it is
     unmodified, and an update overwrites it and updates the manifest. When
     it differs, lds reports it as modified with a diff, and refuses
     without `--force`.
   - **Three-way merge: a stretch goal, never blocked.** Embedded history
     plus recorded vars give base, ours and theirs. Do not ship any design
     that loses one of the three.
   - **Pages and the "never replaces" rule.** A template change reaches an
     existing page only through the explicit update verb, run on named
     pages. That verb refuses on conflict. No other command touches page
     content.
   - **Manifest upkeep.** A page that is moved or deleted leaves a stale
     entry. `check` reports it, and a mechanical fix-up updates it.
