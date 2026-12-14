// Package closeverb implements `lds shape close`: after the extract
// commit and the reshape commit, it deletes the sources of the shape
// manifest and the shape workspace, .lds/shape/ (brief, decision 5;
// shape plan, item F). It runs the analysis of lds shape validate first,
// and deletes nothing when that has an error finding or a page is not written.
// The package is closeverb because close is a Go builtin.
package closeverb

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/surface"
	"github.com/procrastivity/lds/internal/verbs/shape/validate"
)

func long() string {
	return `Close the shape work: delete the source files of the shape manifest,
` + shape.File + `, and then the shape manifest itself.

Run lds shape close last. First commit the pages that lds shape extract
wrote. Then reshape the pages and fix their links in a second commit.
Then run lds shape close, and commit its deletions. Git keeps the
sources in its history. lds shape close does not renumber the ADRs: the
manifest's to paths gave their numbers.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. Use --project-root to name the root.

lds shape close first checks the manifest as lds shape validate does. It
refuses (refusal.shape-open) and deletes nothing when:
  - the manifest has an error finding. It prints the output of lds shape
    validate first. A source that changed after lds shape scan is a
    finding (shape.source-stale): its changes are in no page, and a
    deleted source would lose them;
  - a page is pending: run lds shape extract first
  - a page differs from the composed bytes and has no matching baseline
    in .lds/shape/extracted.yaml
  - the former-ID page is missing, foreign or out of date.
An exact match needs no record. Before reshaping, run lds shape extract
and commit its evidence with the pages. For an unverified change, save
the edits, move the page aside, extract again and review the edits
before you reapply them.

Then lds shape close:
  1. deletes each source file. It keeps the folders, also an empty one;
  2. removes the .lds/manifest.yaml entry of each source that lds
     rendered, such as a page of lds new;
  3. rebuilds the README index of each folder that lost a page, as lds
     shape extract does. A README that it cannot update stays as it is,
     with a warning on stderr;
  4. writes .lds/manifest.yaml once, when it changed;
  5. deletes the extraction evidence and ` + shape.File + `,
     and removes ` + shape.Dir + `/ when
     it is then empty. When the folder holds other files, it stays, with
     a warning.
When a step fails, the error names the files that it deleted.

Last, lds shape close finds each link to a deleted source, in the pages
that lds check reads, and writes a warning on stderr:
"<page>:<line>: links to deleted <source>". lds check then reports these
links as link.broken.

It also finds each line that names the path of a deleted source in plain
text or in a code span, in any file that git lists (tracked, or untracked
and not ignored): a page, a page below other/, a code comment, a script
or a config file. A file names a source by its path from the root, or by
its path from its own folder. It writes a warning for each such line:
"<file>:<line>: names deleted <source>". lds check does not find these
lines. Point each one to the page that now holds the fact. A line that a
link warning already reports is not repeated. A warning does not change
the exit code.

The run prints "deleted <source>" for each source, "updated <readme>" or
"current <readme>" for each README index, "deleted ` + shape.File + `",
and "removed ` + shape.Dir + `/".

With --json, stdout is one JSON value. It holds the root, the deleted
sources, the sources whose .lds/manifest.yaml entries it removed
(manifestEntries), the READMEs (as lds shape extract gives them), the
workspace (removed or kept), the links (page, line, source), and the
mentions (file, line, source). With a
finding, stdout is the JSON value of lds shape validate.`
}

// Command constructs the `lds shape close` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "close",
		Short: "delete the shaped sources and the shape workspace, after the extract and reshape commits",
		Long:  long(),
		Example: `  lds shape validate
  lds shape close
  lds shape close --json`,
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

// WriteText writes one "deleted <source>" line for each source, then one
// "updated <readme>" or "current <readme>" line for each README index,
// then the lines of the shape manifest and of its folder.
func WriteText(w io.Writer, res *Result) error {
	for _, s := range res.Deleted {
		if _, err := fmt.Fprintf(w, "deleted %s\n", s); err != nil {
			return err
		}
	}
	for _, r := range res.Readmes {
		if r.Status != scaffold.IndexUpdated && r.Status != scaffold.IndexCurrent {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s %s\n", r.Status, r.Path); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "deleted %s\n", shape.File); err != nil {
		return err
	}
	if res.Workspace == WorkspaceRemoved {
		if _, err := fmt.Fprintf(w, "removed %s/\n", shape.Dir); err != nil {
			return err
		}
	}
	return nil
}

// WriteWarnings writes each README warning, the warning for a kept
// .lds/shape/ folder, one warning for each link to a deleted source, and
// one for each line that names a deleted source, each as one "lds: shape close: <warning>" line.
func WriteWarnings(w io.Writer, res *Result) error {
	var warnings []string
	for _, r := range res.Readmes {
		if r.Warning != "" {
			warnings = append(warnings, r.Warning)
		}
	}
	if res.Workspace == WorkspaceKept {
		warnings = append(warnings, KeptWarning)
	}
	for _, l := range res.Links {
		warnings = append(warnings, fmt.Sprintf("%s:%d: links to deleted %s", l.Page, l.Line, l.Source))
	}
	for _, m := range res.Mentions {
		warnings = append(warnings, fmt.Sprintf("%s:%d: names deleted %s", m.File, m.Line, m.Source))
	}
	for _, s := range warnings {
		if _, err := fmt.Fprintf(w, "lds: %s: %s\n", verb, s); err != nil {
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
