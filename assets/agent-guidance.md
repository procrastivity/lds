Run `lds check` after you change a project's documentation, and fix every
error it reports before you commit. Advisory findings never fail the run.
lds creates files and makes mechanical edits, such as an index link; it
does not rewrite a page's content, so content changes are yours to make
and to show in the git diff. Do not invent facts: when a fact is missing,
leave a `TODO:` stub.
