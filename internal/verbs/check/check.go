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
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/surface"
)

const long = `Check the project's documents against .lds/config.yaml.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. Use --project-root to name the root.

Each finding prints as one line: path:line: severity: code: message,
sorted by path, line and code. An error finding makes the run exit 1;
an advisory finding never fails the run. With --json, the report is one
JSON value on stdout.`

// Command constructs the `lds check` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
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

			if flags.JSON {
				return report.WriteJSON(streams.Out)
			}
			if flags.Verbose {
				if err := report.WriteSkipped(streams.Err); err != nil {
					return err
				}
			}
			return report.WriteText(streams.Out)
		},
	}
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// Run checks proj and returns the finished report. Each rule group adds
// its findings here.
func Run(proj *project.Project) (*Report, error) {
	report := NewReport(proj.Root)
	report.Finish()
	return report, nil
}
