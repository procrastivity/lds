// Package surveyverb implements `lds survey [--untracked] [--fresh]`: it
// finds the Markdown files of a project with git, suggests a kind for
// each, records the files that cite it, and writes the survey state,
// .lds/survey/manifest.yaml (survey spec). A later run compares the
// project with the state and reports what to do next.
package surveyverb

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/surface"
	"github.com/procrastivity/lds/internal/survey"
)

func long() string {
	return `Survey the Markdown files of a project. For each file, the survey
records its sha256, its line count, a suggested kind, and the tracked
files that are not Markdown and that name its path, or that embed it with
//go:embed. It writes the
survey state, ` + survey.File + `. It writes nothing else.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. When no folder holds one, the root is the current
folder. Use --project-root to name the root. The root must be in a git
work tree (refusal.not-git). The survey lists files with git ls-files.
A symbolic link is skipped, with a warning.

The kinds, in the order that decides a tie:

  lds-page      a layer, user type or other/ folder page, or a track
                README, and .lds/config.yaml exists
  tool-state    a folder in the path starts with "."
  vendored      a folder in the path is vendor or node_modules
  fixture       a folder in the path is testdata, fixtures or __fixtures__
  legal         LICENSE*, NOTICE* or COPYING*, or a third-party folder
  cited         a code, config or staying Markdown file names its path,
                its distinctive base name, or a folder that holds it
                (an lds page cites only by path or Markdown link)
  root-readme   README.md in the project root
  local-readme  README.md in a folder that also holds code
  doc           any other Markdown file

The survey does not set a disposition (shape, move-other, stay or
ignore). The skill and the user set it in the state. A file of the kind
cited, root-readme or doc waits for one. The other kinds have a default.

The first run writes the state. A later run keeps each disposition, track
and note, and compares each file with the state. It reports the new,
changed and deleted files, and each file whose kind changed. It marks a
changed file that has a disposition with changed: true.
It warns when the git work tree has changes. Then it prints the next
step. The first of these that applies:

  - check the disposition of each changed file that has one
  - give a disposition to each file that has none
  - run lds init, when .lds/config.yaml does not exist
  - run lds shape scan, when a shape or move-other file is not in the
    shape manifest, or a move-other file has no entry yet
  - the next shape verb, when the shape manifest exists: lds shape scan
    for a source that changed, lds shape validate for a finding or a
    missing source, recovery instructions for a changed page without
    a baseline, lds shape extract for a page not written or a
    former-ID page that is out of date, else lds shape close
  - run lds check, when it has error findings
  - nothing to do

--untracked also lists the untracked files that git does not ignore.
--fresh drops the state and runs as the first run. It drops every
disposition, so use it only when you want a new start. A state that does
not parse, or that breaks a rule, is refusal.survey-invalid. For a YAML
error, quote the value that holds a colon followed by a space, or a #.

With --json, stdout is one JSON value.`
}

// Command constructs the `lds survey` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	var opts Options
	cmd := &cobra.Command{
		Use:   "survey",
		Short: "survey the Markdown files of a project and report what to do next",
		Long:  long(),
		Example: `  lds survey
  lds survey --untracked
  lds survey --fresh`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cliflags.FromContext(cmd.Context())
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			opts.Cwd, opts.ProjectRoot = cwd, flags.ProjectRoot
			res, err := Run(opts)
			if err != nil {
				return err
			}
			if flags.JSON {
				return WriteJSON(streams.Out, res)
			}
			if err := WriteWarnings(streams.Err, res); err != nil {
				return err
			}
			return WriteText(streams.Out, res)
		},
	}
	cmd.Flags().BoolVar(&opts.Untracked, "untracked", false, "also list the untracked files that git does not ignore")
	cmd.Flags().BoolVar(&opts.Fresh, "fresh", false, "drop the survey state and run as the first run")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// WriteWarnings writes one "lds: survey: warning: <text>" line for each
// warning.
func WriteWarnings(w io.Writer, res *Result) error {
	for _, s := range res.Warnings {
		if _, err := fmt.Fprintf(w, "lds: %s: warning: %s\n", verb, s); err != nil {
			return err
		}
	}
	return nil
}

// WriteText writes the report.
func WriteText(w io.Writer, res *Result) error {
	p := func(format string, a ...any) error {
		_, err := fmt.Fprintf(w, format+"\n", a...)
		return err
	}
	if err := p("%s %s: %d Markdown files", res.State, survey.File, res.Files); err != nil {
		return err
	}
	for _, k := range survey.Kinds {
		if n := res.Kinds[k]; n > 0 {
			if err := p("  %s: %d", k, n); err != nil {
				return err
			}
		}
	}
	lists := []struct {
		label string
		es    []Entry
	}{
		{"new", res.New},
		{"changed", res.Changed},
		{"deleted", res.Deleted},
		{"changed, with a disposition", res.Flagged},
		{"no disposition", res.Undecided},
	}
	for _, l := range lists {
		for _, e := range l.es {
			if err := p("%s: %s (%s, %d lines)", l.label, e.Path, e.Kind, e.Lines); err != nil {
				return err
			}
		}
	}
	for _, k := range res.KindChanged {
		if err := p("kind changed: %s (%s to %s)", k.Path, k.From, k.To); err != nil {
			return err
		}
	}
	return p("next: %s", res.Next.Message)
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
