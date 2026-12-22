// Package validate implements `lds shape validate`: it checks the shape
// manifest, .lds/shape/manifest.yaml, against its sources and the project,
// and reports each finding, the coverage of each source and the state of
// each target page (shape plan, item D). It writes nothing.
//
// Analyze and Compose are the shared core: lds shape extract writes the
// pages that Compose gives, and lds shape extract and lds shape close act
// only on what Analyze reports.
package validate

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/surface"
)

func long() string {
	return `Check the shape manifest, ` + shape.File + `, against its source
files and the project. lds shape validate writes nothing.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. Use --project-root to name the root. A project with no
shape manifest is not-found.shape-manifest: run lds shape scan first.

lds shape validate checks that:
  - each source exists and is as lds shape scan recorded it
    (shape.source-missing, shape.source-stale);
  - each range is in a recorded source and ends in it
    (shape.source-unknown, shape.range-invalid);
  - no two ranges in a file share a line, placed or excluded
    (shape.overlap);
  - each non-blank source line is in a range (shape.gap). A blank line in
    no range is free;
  - each entry has its own id and its own target (shape.duplicate-id,
    shape.duplicate-target);
  - each target is a new .md page in a track or a layer folder, not a
    source, and not in a skipped layer. It is not a README.md, except
    below an other/ folder, and never the index of other/ itself
    (shape.target-invalid, shape.target-skipped);
  - each target in the decisions folder is NNNN-kebab-title.md, with a
    number that no other entry and no existing ADR has (shape.adr-name,
    shape.adr-number);
  - each alias is in a project that uses the reference layer, and no
    former ID is the alias of two entries (shape.aliases-skipped,
    shape.alias-duplicate);
  - with a title, the ranges hold no Setext heading, and the headings
    stay at H6 or above after the shift (shape.setext-heading,
    shape.heading-depth);
  - each header is a table header row and a delimiter row with the same
    number of cells, outside code, and the first range of its entry
    starts with a table row that has a pipe, and is not the header row of
    a table with its own delimiter row (shape.header-invalid).

It also gives an advisory finding when some entries of a source have
aliases and other entries of it have none (shape.alias-partial). It
looks at the first non-blank line of the first range, in that source, of each
entry without an alias. When that line starts with the ID pattern of an alias
in the source, the finding names the entry. The ID pattern is a leading
ID such as D12 or ADR-0003, in lower case, without a space or hyphen
between the letters and the number. Each run of digits becomes #, so D12,
D-7 and D 7 all give d#.

It gives another advisory finding when five or more entries of a source
have aliases with one ID pattern and each of them goes to the decisions
folder (shape.adr-every-row). Most rows of a decision log are not ADRs.
Give each row the ADR test in lds asset guide/create.md again.

An advisory finding never fails the run.

Each finding prints as one line: path:line: severity: code: message. A
whole-file finding omits the line number. The path is the shape
manifest, at the line of the source, entry or
exclusion; for a gap, it is the source file, at the first line of the
gap. Then one line for each source gives its placed, excluded and free
blank lines, and one line for each entry gives the state of its target:
pending (it does not exist), extracted (it holds what lds shape extract
writes), changed (it holds other bytes) or unknown (the entry has a
finding, or a source is not current). For a changed page, the baseline
shows whether extract created or verified the original page. Without a
matching baseline, lds shape close refuses to delete any source.

An error finding makes the run exit 1 with shape.findings-present. With
--json, stdout is one JSON value: the root, the manifest, the findings
(severity: error or advisory), the sources (path, lines, placed,
excluded, blank, status: fresh, stale or missing) and the targets (id, to, state, lines, baseline: created,
verified or an empty string when no record matches).`
}

// Command constructs the `lds shape validate` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "check the shape manifest's coverage, ranges and targets",
		Long:  long(),
		Example: `  lds shape validate
  lds shape validate --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cliflags.FromContext(cmd.Context())
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			proj, err := project.Open(cwd, flags.ProjectRoot)
			if err != nil {
				return err
			}
			if flags.Verbose && !flags.JSON {
				if _, err := fmt.Fprintf(streams.Err, "%s: project root %s\n", verb, proj.Root); err != nil {
					return err
				}
			}
			report, err := Run(proj)
			if err != nil {
				return err
			}
			if flags.JSON {
				err = WriteJSON(streams.Out, report)
			} else {
				err = WriteText(streams.Out, report)
			}
			if err != nil {
				return err
			}
			return FindingsError(report)
		},
	}
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// FindingsError returns the CodeFindingsPresent error when the report has
// an error finding.
func FindingsError(r *Report) error {
	n := r.Errors()
	if n == 0 {
		return nil
	}
	return ldserr.New(CodeFindingsPresent, fmt.Sprintf("%d error finding(s) reported; see above", n))
}

// WriteText writes one "path:line: severity: code: message" line for each
// finding, omitting the line number for a whole-file finding. Then it
// writes each source's coverage and one "<state> <to>" line for each target.
func WriteText(w io.Writer, r *Report) error {
	for _, f := range r.Findings {
		where := f.Path
		if f.Line != 0 {
			where = fmt.Sprintf("%s:%d", f.Path, f.Line)
		}
		if _, err := fmt.Fprintf(w, "%s: %s: %s: %s\n", where, f.Severity, f.Code, f.Message); err != nil {
			return err
		}
	}
	for _, s := range r.Sources {
		if _, err := fmt.Fprintf(w, "%s: %d placed, %d excluded, %d blank free, %d lines\n", s.Path, s.Placed, s.Excluded, s.Blank, s.Lines); err != nil {
			return err
		}
	}
	for _, t := range r.Targets {
		detail := ""
		if t.Baseline != "" {
			detail = " (baseline: " + t.Baseline + ")"
		} else if t.State == StateChanged {
			detail = " (no matching baseline)"
		}
		if _, err := fmt.Fprintf(w, "%s %s%s\n", t.State, t.To, detail); err != nil {
			return err
		}
	}
	return nil
}

// WriteJSON writes the report as one JSON value.
func WriteJSON(w io.Writer, r *Report) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(b))
	return err
}
