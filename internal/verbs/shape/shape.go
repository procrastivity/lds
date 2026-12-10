// Package shapeverb implements `lds shape`, the parent of the shape
// route's verbs (brief, decision 5; shape plan, item A). The parent runs
// no work itself. Each leaf is a package below this one, such as
// internal/verbs/shape/scan, with its own Command, and Command here adds
// it. Each leaf is surface.Plumbing; the parent has no surface kind,
// because the manifest walk lists only the leaves.
package shapeverb

import (
	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/shape"
	closeverb "github.com/procrastivity/lds/internal/verbs/shape/close"
	"github.com/procrastivity/lds/internal/verbs/shape/extract"
	"github.com/procrastivity/lds/internal/verbs/shape/scan"
	"github.com/procrastivity/lds/internal/verbs/shape/validate"
)

func long() string {
	return `Shape existing documents into LDS pages. The shape manifest,
` + shape.File + `, records the source files, and the ranges of
their lines that go into each page or stay out.

lds shape scan records the source files. lds shape validate checks the
manifest's coverage, ranges and targets. lds shape extract writes the
pages from the ranges. After the extract and reshape commits, lds shape
close deletes the sources and the shape manifest.

lds shape alone prints this help. An unknown subcommand is a usage
error.`
}

// Command constructs the `lds shape` parent command and adds its leaves.
func Command(streams *iostreams.Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "shape",
		Short: "shape existing documents into pages, through the shape manifest",
		Long:  long(),
		Example: `  lds shape scan notes.md
  lds shape validate
  lds shape extract
  lds shape close`,
		// NoArgs and a RunE that prints the help make an unknown
		// subcommand a usage error. Without a RunE, Cobra prints the help
		// for it and exits 0.
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(scan.Command(streams))
	cmd.AddCommand(validate.Command(streams))
	cmd.AddCommand(extract.Command(streams))
	cmd.AddCommand(closeverb.Command(streams))
	return cmd
}
