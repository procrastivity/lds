// Package extract implements `lds shape extract`: it writes the page of
// each entry of the shape manifest, .lds/shape/manifest.yaml, from the
// entry's source ranges, and adds the pages to their README indexes
// (shape plan, item E). It runs the analysis of lds shape validate first,
// and writes nothing when that has an error finding.
package extract

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/surface"
	"github.com/procrastivity/lds/internal/verbs/shape/validate"
)

func long() string {
	return `Write the page of each entry in the shape manifest, ` + shape.File + `.
The page holds the lines of the entry's from ranges, copied as they are.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. Use --project-root to name the root.

lds shape extract first checks the manifest as lds shape validate does.
When there is an error finding, it prints the output of lds shape validate,
writes nothing, and exits 1 with shape.findings-present.

lds shape extract never replaces a page. When a target exists with
other bytes than the page that it would write, it refuses
(refusal.target-exists), names each such target, and writes nothing.

The page holds the ranges in the order of from, with one blank line
between two ranges. The bytes of each line stay the same, also "\r" and
the indentation. When the last line of a range has no "\n", the page
gets one there. With a title, the page starts with "# <title>" and a
blank line. Then each ATX (#) heading of the ranges moves by the same
number of levels, so that the shallowest heading is H2. A heading in a
code block does not move. The line count of the page is the sum of the
range lines, the blank lines between ranges, the header lines, and 2 for
a title.

An entry can have a header, which is a table header row and delimiter
row from a source. The page holds the header lines first, after any
title, with no blank line before the first range. The lines stay as they
are, and the count of the page includes them. An entry with a header
gets no H1 promotion.

With no title, the first non-blank line of the first range can be a
heading of its own, such as "## Name", with no other heading as
shallow in the ranges. Then that heading becomes the H1 of the page, and
the deeper headings move by the same number of levels. No line is added,
so the line count does not change. Without this, the page has no H1, and
a title would repeat the heading.

One more change: an entry that moves one whole source file,
with no title, into an other/ folder gets its relative links rewritten.
Each relative link, image link and link definition keeps its target, as
read from the new folder. A URL, an absolute path, a pure #anchor link
and any link in code stay. A #fragment and a ?query stay. The line count
does not change.

lds shape extract creates each page that does not exist, in the order of
the entries. A page that holds what lds shape extract would write is
current, and it stays as it is. The pages get no entry in
.lds/manifest.yaml.

Then lds shape extract adds the new pages to the README index of their
folder, as lds new does: only when the README still matches its manifest
entry. A page in an other/ folder goes into the index of that folder,
with its path below it. The first page creates that README, and the
track README links the folder. A README that it cannot update stays as
it is, with a warning on stderr; the run still exits 0. A folder with no
README index, such as an appendices folder, gets no index update. Then it
writes
.lds/manifest.yaml once, with the new entries of the READMEs.

When an entry has aliases, or the former-ID page has rows of the sources of the
manifest, lds shape extract also writes the former-ID page,
engineering/reference/former-ids.md, in the reference layer. The page has
one table with the columns Former ID, Source and Page. It is a plain page: it
has no template and no entry in .lds/manifest.yaml. Each run merges it by
source. It writes one row for each alias of the manifest, in the order of the
entries. It replaces the rows whose Source is a source of the manifest, and
keeps every other row as it is, so that a second route keeps the rows of
the first. A new page goes into the README index of the reference layer.
A page that exists and does not start with the heading "# Former IDs" is
refusal.target-exists. A changed page of an entry stays as it is. When only
the former-ID page needs work, lds shape extract writes it and does not
refuse the changed pages. It prints "kept <page> (changed)" for each such
page, and a warning on stderr: check that each one holds the text of its
source before lds shape close.

lds shape extract records each new page and each exact match in
.lds/shape/extracted.yaml. It upgrades a version 1 shape manifest to
version 2 before recording the first baseline. Commit both files with
the pages. Then reshape the pages in a separate commit. A changed page
that extract kept gets no new baseline.

The run prints one line for each entry: "created <page> (<n> lines)" or
"current <page>". With aliases, it prints "created <page> (<n> rows)" or
"updated <page> (<n> rows)" for the former-ID page. Then it prints
"created <readme>" or "updated <readme>" for each README index that it
created or updated. When only the evidence changed, it reports the file.
When it wrote nothing, it prints "` + AlreadyCurrent + `".

With --json, stdout is one JSON value. It holds the root, the targets
(id, to, state: created, current or changed, sha256, lines; for a changed
page, the sha256 and lines are those of the file), the READMEs (path,
status: created, updated, current, kept-modified, kept-unmanaged,
kept-base-unknown, missing or none, a warning, and the pages), and the
status of .lds/manifest.yaml (updated or unchanged). evidenceUpdated
reports a write to .lds/shape/extracted.yaml. With aliases, it also
holds formerIds (path, state: created, updated or current, rows). With a
finding, stdout is the JSON value of lds shape validate.`
}

// Command constructs the `lds shape extract` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "extract",
		Short: "write the shape manifest's ranges into pages, and add them to their README indexes",
		Long:  long(),
		Example: `  lds shape validate
  lds shape extract
  lds shape extract --json`,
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
			report, res, err := Run(proj)
			if err != nil {
				if report != nil && report.Errors() > 0 {
					// The findings go to stdout, as lds shape validate
					// writes them.
					if werr := writeReport(streams.Out, report, flags.JSON); werr != nil {
						return werr
					}
				}
				return err
			}
			if flags.JSON {
				return WriteJSON(streams.Out, res)
			}
			if err := WriteText(streams.Out, res); err != nil {
				return err
			}
			return WriteWarnings(streams.Err, res)
		},
	}
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// writeReport writes the analysis as lds shape validate does.
func writeReport(w io.Writer, report *validate.Report, asJSON bool) error {
	if asJSON {
		return validate.WriteJSON(w, report)
	}
	return validate.WriteText(w, report)
}

// WriteText writes one "created <to> (<n> lines)" or "current <to>" line
// for each target, then one "created <readme>", "updated <readme>" or
// "current <readme>" line
// for each README index. It writes AlreadyCurrent when the run created
// no page.
func WriteText(w io.Writer, res *Result) error {
	if !res.Wrote() {
		_, err := fmt.Fprintln(w, AlreadyCurrent)
		return err
	}
	for _, t := range res.Targets {
		var err error
		switch t.State {
		case StateChanged:
			_, err = fmt.Fprintf(w, "kept %s (changed)\n", t.To)
		case StateCreated:
			unit := "lines"
			if t.Lines == 1 {
				unit = "line"
			}
			_, err = fmt.Fprintf(w, "created %s (%d %s)\n", t.To, t.Lines, unit)
		default:
			_, err = fmt.Fprintf(w, "current %s\n", t.To)
		}
		if err != nil {
			return err
		}
	}
	if res.EvidenceUpdated && !res.Created() {
		if _, err := fmt.Fprintf(w, "updated %s\n", shape.EvidenceFile); err != nil {
			return err
		}
	}
	if f := res.FormerIDs; f != nil && f.State != StateCurrent {
		unit := "rows"
		if f.Rows == 1 {
			unit = "row"
		}
		if _, err := fmt.Fprintf(w, "%s %s (%d %s)\n", f.State, f.Path, f.Rows, unit); err != nil {
			return err
		}
	}
	for _, r := range res.Readmes {
		if r.Status != ReadmeCreated && r.Status != ReadmeUpdated && r.Status != ReadmeCurrent {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s %s\n", r.Status, r.Path); err != nil {
			return err
		}
	}
	return nil
}

// WriteWarnings writes each README warning as one
// "lds: shape extract: <warning>" line. It also writes one warning that
// names the changed pages that the run kept.
func WriteWarnings(w io.Writer, res *Result) error {
	var kept []string
	for _, t := range res.Targets {
		if t.State == StateChanged {
			kept = append(kept, t.To)
		}
	}
	if len(kept) > 0 {
		if _, err := fmt.Fprintf(w, "lds: %s: kept the changed %s %s: check that each page holds the text of its source before you run lds shape close\n",
			verb, map[bool]string{true: "pages", false: "page"}[len(kept) > 1], strings.Join(kept, ", ")); err != nil {
			return err
		}
	}
	for _, r := range res.Readmes {
		if r.Warning == "" {
			continue
		}
		if _, err := fmt.Fprintf(w, "lds: %s: %s\n", verb, r.Warning); err != nil {
			return err
		}
	}
	return nil
}

// WriteJSON writes res as one JSON value.
func WriteJSON(w io.Writer, res *Result) error {
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(b))
	return err
}
