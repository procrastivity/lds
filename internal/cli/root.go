// Package cli is the one registration point for every verb (C1.3): it
// builds the root Cobra command, binds its global flags once, and maps
// whatever Execute returns to the process exit code. cmd/lds/main.go
// does nothing beyond calling into this package.
package cli

import (
	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/buildinfo"
	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	assetverb "github.com/procrastivity/lds/internal/verbs/asset"
	"github.com/procrastivity/lds/internal/verbs/assetexport"
	"github.com/procrastivity/lds/internal/verbs/assetupdate"
	checkverb "github.com/procrastivity/lds/internal/verbs/check"
	doctorverb "github.com/procrastivity/lds/internal/verbs/doctor"
	initverb "github.com/procrastivity/lds/internal/verbs/init"
	installverb "github.com/procrastivity/lds/internal/verbs/install"
	manifestverb "github.com/procrastivity/lds/internal/verbs/manifest"
	newverb "github.com/procrastivity/lds/internal/verbs/new"
	shapeverb "github.com/procrastivity/lds/internal/verbs/shape"
	surveyverb "github.com/procrastivity/lds/internal/verbs/survey"
	"github.com/procrastivity/lds/internal/verbs/templateupdate"
	uninstallverb "github.com/procrastivity/lds/internal/verbs/uninstall"
	versionverb "github.com/procrastivity/lds/internal/verbs/version"
)

// NewRootCommand builds the lds root command with its global flags
// bound and every verb registered. It is the only place any verb package
// gets imported — no ad hoc init() side effects live anywhere else (C1.3).
func NewRootCommand(streams *iostreams.Streams, build buildinfo.Info) *cobra.Command {
	root := &cobra.Command{
		Use:   "lds",
		Short: "lds — layered documentation: scaffold, shape, create and check a project's docs",
		// We render every error ourselves (see Execute) so human and
		// --json modes come from one code path; Cobra's own printing
		// would double up or bypass the --json envelope (C2.5).
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			jsonOut, err := cmd.Flags().GetBool("json")
			if err != nil {
				return err
			}
			verbose, err := cmd.Flags().GetBool("verbose")
			if err != nil {
				return err
			}
			projectRoot, err := cmd.Flags().GetString("project-root")
			if err != nil {
				return err
			}
			cmd.SetContext(cliflags.WithFlags(cmd.Context(), cliflags.Flags{
				JSON: jsonOut, Verbose: verbose, ProjectRoot: projectRoot,
			}))
			return nil
		},
	}
	root.SetOut(streams.Out)
	root.SetErr(streams.Err)

	root.PersistentFlags().Bool("json", false, "emit the success payload as one JSON value")
	root.PersistentFlags().BoolP("verbose", "v", false, "extra diagnostic lines on stderr")
	root.PersistentFlags().String("project-root", "", "name the project root: the folder whose documents check reads, init sets up and new writes into, and whose .lds/assets/ overrides shipped assets")

	root.AddCommand(versionverb.Command(streams, build))
	root.AddCommand(manifestverb.Command(streams, build, root))
	root.AddCommand(installverb.Command(streams, build, root))
	root.AddCommand(uninstallverb.Command(streams))
	root.AddCommand(doctorverb.Command(streams, build, root))

	// Register the tool's own verbs here, one package per verb under
	// internal/verbs/ (C1.4). Every Command constructor ends with
	// surface.Annotate — the manifest walk hard-errors without it (C3.2).
	root.AddCommand(checkverb.Command(streams))
	asset := assetverb.Command(streams)
	asset.AddCommand(assetexport.Command(streams))
	asset.AddCommand(assetupdate.Command(streams))
	root.AddCommand(asset)
	root.AddCommand(initverb.Command(streams))
	root.AddCommand(newverb.Command(streams))
	root.AddCommand(templateupdate.Command(streams))
	// shape is a parent command: its leaves carry the surface kind.
	root.AddCommand(shapeverb.Command(streams))
	root.AddCommand(surveyverb.Command(streams))

	return root
}
