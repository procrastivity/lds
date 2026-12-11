# Appendices

- **Appendices.** All three use `<layer>/appendices/<doc>/`.

7. **Appendices: keep them as a convention that the CLI supports, with
   advisory thresholds.**
   - **Layout:** unchanged, `<layer>/appendices/<page-basename>/<name>.md`.
     ADRs never take appendices.
   - **`lds new appendix <page> <title>`** creates the file with one parent
     line (`> **Parent**: [Page](../../page.md)`) and adds a link to it in
     the parent page. The old duplicate footer goes.
   - **`check`, structure:** an appendix needs an existing parent, and the
     parent must link to it. An unlinked appendix is an orphan.
   - **`check`, advisory:** it reports a code block of 50 lines or more, a
     table of 20 rows or more, or a list of 10 items or more in a main page
     as "consider an appendix". These findings never fail the run. The three
     numbers are in `.lds/config.yaml`.
   - The "always appendix" pattern rules (complete files, error catalogs,
     shell scripts) become guidance in the refine mode, not CLI rules.
