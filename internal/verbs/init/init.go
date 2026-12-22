// Package initverb implements `lds init`: it writes a project's
// .lds/config.yaml from the selection flags, scaffolds a README in each
// track root and each used layer folder, and records each file it renders
// in .lds/manifest.yaml. It creates only missing files and never changes
// an existing one, except .lds/.gitignore: when that file has no updates/
// line, init appends the line. It records an existing README that has no
// manifest entry. So a second run reports "already current".
package initverb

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
	"github.com/procrastivity/lds/internal/surface"
	"github.com/procrastivity/lds/internal/templates"
)

// AlreadyCurrent is the human output of a run that wrote nothing.
const AlreadyCurrent = "lds init: already current"

func long() string {
	var layers strings.Builder
	for _, name := range templates.Layers() {
		def, skip := templates.Default(name)
		if skip {
			def = templates.Skip
		}
		fmt.Fprintf(&layers, "  %-15s %s (default: %s)\n", name, strings.Join(templates.Options(name), ", "), def)
	}
	return `Set up LDS in a project: write its config, and write a README in each
track root, used layer folder, and user type folder that has a page or
a subfolder.

lds init works in the current folder, or in the folder that
--project-root names. It does not look in the folders above. When that
folder has no .lds/ but a folder above it has one, lds init refuses
(refusal.nested-project), so that it never starts a project inside
another project.

lds init does these steps:

  1. When .lds/config.yaml does not exist, it writes the config from the
     flags and the defaults. When the config exists, it reads it, and it
     compares the config with each flag that you give. A flag that
     disagrees refuses (refusal.config-differs). lds init never changes
     the config.
  2. It keeps the recovery bundles of lds template update and lds asset
     update out of git. When .lds/.gitignore does not exist, it writes
     the file with the line "updates/". When the file exists without
     that line, it adds the line and keeps the other lines.
  3. It writes a README.md in the engineering track root, in each layer
     folder that the config uses, in the user track root, and in each of
     its four type folders that have a page or a subfolder. A type folder
     with neither gets no README. lds new and lds shape extract create it
     with the first page. A type README that exists in a folder with no
     page stays, and init records it. Each README lists the pages in its
     folder. The user root also links populated type folders and survey
     stay files in that root. A template in .lds/assets/templates/
     replaces the shipped template.
  4. It records each README that it writes in .lds/manifest.yaml, with
     the template and the values that rebuild the file.
  5. It records each README that exists with no manifest entry. It
     renders the README from the folders as they are now: first with the
     current template, then with each earlier version that lds shipped.
     For the authority order, it also tries each text that lds shipped.
     A README that equals a render gets that entry. A
     README that equals no render gets the entry of the current render,
     and a warning: lds treats it as hand-edited, so lds new does not
     change its index.

lds init writes only the files that do not exist. It never changes a
file that exists, whatever its content, except the "updates/" line in
.lds/.gitignore. It records no page other than
a README. It does not follow a symlink on
a path that it writes (refusal.unsafe-path). When it wrote nothing, it
prints "` + AlreadyCurrent + `" and exits 0.

Layers and templates (--layer <layer>=<template>, or <layer>=skip):

` + layers.String() + `
Each run prints one "created <path>" line for each file that it
creates, an "updated .lds/.gitignore" line when it adds the "updates/"
line, and one "recorded <path>" line for each README that it records.
With -v, stderr also gets one "kept <path>" line for each
README that exists already. With --json, stdout is one JSON value:
the root, the status (created or current), the config status, the
ignore file status (created, updated or current), the created files with their sha256, the kept READMEs, the recorded READMEs
with their match (current, history or edited), the manifest status
(created, updated or current), and the warnings.

When the user track holds Markdown outside its four type folders and
other/, init writes one warning on stderr for each such file or folder.
Files with dispositions in valid survey state do not count. The warning
names lds survey as the next step. It never changes the exit code.`
}

// Command constructs the `lds init` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	var opts Options
	cmd := &cobra.Command{
		Use:   "init",
		Short: "write the project's config and scaffold a README in each track and layer folder",
		Long:  long(),
		Example: `  lds init
  lds init --layer specs=spec-rfc --layer behaviors=behavior-gherkin
  lds init --engineering docs/engineering --user docs/user
  lds init --no-user-track --project-root ../other-project`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cliflags.FromContext(cmd.Context())
			opts.EngineeringSet = cmd.Flags().Changed("engineering")
			opts.UserSet = cmd.Flags().Changed("user")

			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			root, err := FindRoot(cwd, flags.ProjectRoot)
			if err != nil {
				return err
			}
			if flags.Verbose && !flags.JSON {
				if _, err := fmt.Fprintf(streams.Err, "init: project root %s\n", root); err != nil {
					return err
				}
			}
			res, err := Run(root, opts)
			if err != nil {
				// C2.2: on failure stdout stays empty. The error message
				// names the files created before it.
				return err
			}
			if flags.JSON {
				return WriteJSON(streams.Out, res)
			}
			if flags.Verbose {
				if err := WriteKept(streams.Err, res); err != nil {
					return err
				}
			}
			if err := WriteWarnings(streams.Err, res); err != nil {
				return err
			}
			return WriteText(streams.Out, res)
		},
	}
	cmd.Flags().StringArrayVar(&opts.Layers, "layer", nil, "select a layer's template, as <layer>=<template> or <layer>=skip (repeatable)")
	cmd.Flags().StringVar(&opts.Engineering, "engineering", DefaultEngineering, "the engineering track root, relative to the project root")
	cmd.Flags().StringVar(&opts.User, "user", DefaultUser, "the user track root, relative to the project root")
	cmd.Flags().BoolVar(&opts.NoUserTrack, "no-user-track", false, "set up no user track")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// WriteText writes one "created <path>" line for each created file, an
// "updated .lds/.gitignore" line when init appended the updates/ line,
// and one "recorded <path>" line for each recorded README, or
// AlreadyCurrent when the run wrote nothing.
func WriteText(w io.Writer, res *Result) error {
	if res.Status == StatusCurrent {
		_, err := fmt.Fprintln(w, AlreadyCurrent)
		return err
	}
	for _, c := range res.Created {
		if _, err := fmt.Fprintf(w, "created %s\n", c.Path); err != nil {
			return err
		}
	}
	if res.Ignore == StatusUpdated {
		if _, err := fmt.Fprintf(w, "updated %s\n", project.IgnoreFile); err != nil {
			return err
		}
	}
	for _, r := range res.Recorded {
		if _, err := fmt.Fprintf(w, "recorded %s\n", r.Path); err != nil {
			return err
		}
	}
	return nil
}

// WriteWarnings writes each warning as one "lds: init: warning: <text>"
// line.
func WriteWarnings(w io.Writer, res *Result) error {
	for _, msg := range res.Warnings {
		if _, err := fmt.Fprintf(w, "lds: %s: warning: %s\n", verb, msg); err != nil {
			return err
		}
	}
	return nil
}

// WriteKept writes one "kept <path>" line for each README that existed.
func WriteKept(w io.Writer, res *Result) error {
	for _, p := range res.Kept {
		if _, err := fmt.Fprintf(w, "kept %s\n", p); err != nil {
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
