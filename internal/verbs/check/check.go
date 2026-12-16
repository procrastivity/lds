// Package check implements `lds check`: it checks a project's documents
// against its .lds/config.yaml and reports each finding with its file,
// line, severity and code. Each rule group lives in its own file.
package check

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/surface"
)

const long = `Check the project's documents against .lds/config.yaml.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. Use --project-root to name the root.

Check reads the .md pages in the tracks and the layer folders, and the
.feature pages in the behaviors folder. A .feature page gets the index
rule and the template marker rules only. When .lds/shape/manifest.yaml
exists, an advisory finding says that a shape route is open.

When the user track root holds Markdown outside its four type folders
and other/, an advisory finding for each such file or folder names
lds survey as the next step. Files with dispositions in valid survey
state do not count. Shape and move-other sources get no unlinked-page
finding. A page in an other/ folder gets no layer or template rule.

Track indexes must link used layer folders and populated user type
folders. Each type folder's README must link its pages. Missing indexes
and README changes from their recorded rendered hashes are advisory.
In a recorded README that still matches its hash, an index label that
differs from the current title of its page is advisory too. Run
lds template update on the README to refresh its labels.
A populated other/ folder in either track needs a README and a link
from the track README. Both findings are advisory. Nested Markdown
counts as content, but the other/ README itself does not.

In a git work tree, two advisory findings keep the recovery bundles in
.lds/updates/ out of git. state.updates-not-ignored says that no ignore
rule covers the folder: run lds init, or add the line "updates/" to
.lds/.gitignore. state.updates-tracked says that git tracks files in the
folder: run git rm -r --cached .lds/updates and commit.

A user type folder that holds its README and nothing else gets the
advisory finding layout.empty-type. A new project has no such folder,
but an older lds init made one for each type. A folder with any other
file, including a hidden file, is not empty. The finding says to run
lds check --fix when .lds/manifest.yaml lists the README, the README
still matches its hash and it holds only "No pages yet.". Otherwise
the finding says why. The README has edits, or the manifest does not
list it: move its text to a page or remove the folder by hand. Or the
README index still lists a page: run lds template update on the type
README and on the user track README, then lds check --fix.

A recorded type README that is missing from a folder with no page gets
index.readme-missing with the same advice. Without --fix, check writes
nothing. With --fix, check removes the README, its manifest entry and
the empty folder for each fixable finding. For a missing README it drops
the manifest entry and the empty folder. It prints one line for each
removal, such as "removed docs/guides/README.md". It then checks again
and reports the second run. The exit code follows the second run. With
--json, the report gets a fixed list with the code, action, kind (file,
folder or manifest-entry) and path of each change. The list is absent
when --fix changed nothing.

Each finding prints as one line: path:line: severity: code: message,
sorted by path, line and code. A whole-file finding omits the line
number. An error finding makes the run exit 1;
an advisory finding never fails the run. With --json, the report is one
JSON value on stdout.`

// Command constructs the `lds check` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	var fix bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "check the project's documents and report each finding",
		Long:  long,
		Args:  cobra.NoArgs,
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
			if flags.Verbose {
				if _, err := fmt.Fprintf(streams.Err, "check: project root %s\n", proj.Root); err != nil {
					return err
				}
			}

			report, err := Run(proj)
			if err != nil {
				return err
			}
			var fixed []Fixed
			if fix {
				fixed, err = Fix(proj, report)
				if err != nil {
					// The error names the files that it deleted. With
					// --json, stdout holds JSON only.
					if !flags.JSON {
						if werr := WriteFixed(streams.Out, fixed); werr != nil {
							return werr
						}
					}
					return err
				}
				if report, err = Run(proj); err != nil {
					return err
				}
				report.Fixed = fixed
			}

			if flags.JSON {
				if err := report.WriteJSON(streams.Out); err != nil {
					return err
				}
				return findingsError(report)
			}
			if flags.Verbose {
				if err := report.WriteSkipped(streams.Err); err != nil {
					return err
				}
			}
			if err := WriteFixed(streams.Out, fixed); err != nil {
				return err
			}
			if err := report.WriteText(streams.Out); err != nil {
				return err
			}
			return findingsError(report)
		},
	}
	cmd.Flags().BoolVar(&fix, "fix", false, "remove each empty user type folder that has an unedited README, "+
		"and drop the manifest entry of a missing type README, then check again")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// Run checks proj and returns the finished report. Each rule group adds
// its findings here.
func Run(proj *project.Project) (*Report, error) {
	report := NewReport(proj.Root)
	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}
	pages, err := scanPages(report, root, proj.Config)
	if err != nil {
		return nil, err
	}
	if err := checkLinks(report, pages, proj.Config); err != nil {
		return nil, err
	}
	if err := checkStructure(report, pages, proj.Config); err != nil {
		return nil, err
	}
	if err := checkEmptyTypes(report, root, proj.Config); err != nil {
		return nil, err
	}
	if err := checkReadmeManifest(report, root, proj.Config); err != nil {
		return nil, err
	}
	if err := checkContent(report, pages, proj.Config); err != nil {
		return nil, err
	}
	if err := checkShape(report, root); err != nil {
		return nil, err
	}
	checkUpdatesState(report, root)
	report.Finish()
	return report, nil
}

// CodeFindingsPresent is the error that makes a run with an error finding
// exit 1. The findings themselves stay on stdout (C2.5).
const CodeFindingsPresent = "check.findings-present"

// findingsError returns the CodeFindingsPresent error when the report has
// an error finding. Advisory findings never fail the run.
func findingsError(r *Report) error {
	if r.Summary.Errors == 0 {
		return nil
	}
	return ldserr.New(CodeFindingsPresent, fmt.Sprintf("%d error finding(s) reported; see above", r.Summary.Errors))
}
