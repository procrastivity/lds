// Package scan implements `lds shape scan [<path>...] [--remove <path>]`:
// it records source files, with the sha256 and the line count of each,
// in the shape manifest, .lds/shape/manifest.yaml (shape plan, item C).
// It changes only the manifest's sources. The entries and exclusions
// stay as written.
package scan

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/surface"
)

func long() string {
	return `Record source files in the shape manifest, ` + shape.File + `.
For each source, the manifest records the sha256 of its bytes and its
line count. lds shape validate uses them to find a source that changed.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. Use --project-root to name the root.

Each <path> is a file or a folder, from the current folder. A file is a
source, whatever its extension. A folder gives every .md file below it,
in all subfolders; the match of .md ignores case. The walk skips hidden
entries (names that start with ".") and symlinks, and writes a warning
for each hidden folder, hidden .md file and symlink. A folder with no .md
file also gets a warning. These warnings do not stop the run.

With paths, lds shape scan adds each source that the manifest does not
record, and refreshes the sha256 and line count of each one that it
does. With no path and no --remove, it refreshes every recorded source.
A recorded source that does not exist now is missing: its manifest entry
stays as it is. A <path> that does not exist is not-found.path.

When the survey state, .lds/survey/manifest.yaml, exists, lds shape scan
with no path and no --remove also scans each file that has the
disposition shape or move-other, as it scans the recorded sources. For
each move-other file that no entry or exclusion names yet, it adds a
whole-file entry to the manifest. The entry moves the file into the
other/ folder of the track that the survey names. The target keeps the
path of the file below the track root that holds it, or below the project
root. For example, docs/handoffs/2026-11.md with track user gets
docs/other/handoffs/2026-11.md. The entry has the confidence high, and
its id comes from the path. A file with no line gets no entry. A survey
file that does not exist and is not recorded is left out.

--remove <path> drops a recorded source from the manifest. It does not
delete the file. Give it once for each source. A path that is not a
recorded source is validation.shape-remove. You can give paths and
--remove in one run, but not the same source in both.

lds shape scan refuses a source (refusal.shape-source) that is outside
the project root, is in .lds/, is a symlink or has one on its path, is
not a regular file, is over 1 MiB, is not valid UTF-8, or holds a NUL
byte. The message names the file and the reason. A refusal writes
nothing: lds shape scan reads every source before it writes.

When the manifest does not exist, lds shape scan creates it, with
version 2, a route ID, sources, and empty entries and excluded lists. Otherwise it
changes only the sources. The entries, the exclusions and their comments
stay, but the YAML layout can change. When no source changed, it does
not write the manifest.

The run prints one line for each source: its status (added, unchanged,
changed, missing or removed), its path and its line count, sorted by
path. Then it prints one "entry <id>: <file> -> <target>" line for each
entry that it wrote from the survey. The last line gives the manifest's
status: created, updated or unchanged.

With --json, stdout is one JSON value. It holds the root, the manifest
status, the sources (path, status, sha256, lines), the entries that it
wrote from the survey (id, file, to) and the skipped entries (path, reason:
hidden, symlink, not-regular or no-markdown).`
}

// Command constructs the `lds shape scan` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	var opts Options
	cmd := &cobra.Command{
		Use:   "scan [<path>...]",
		Short: "record source files, with their sha256 and line count, in the shape manifest",
		Long:  long(),
		Example: `  lds shape scan engineering/implementation/restart-brief.md
  lds shape scan notes/
  lds shape scan
  lds shape scan --remove notes/old.md`,
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cliflags.FromContext(cmd.Context())
			opts.Paths = args
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			opts.Cwd = cwd
			proj, err := project.Open(cwd, flags.ProjectRoot)
			if err != nil {
				return err
			}
			if flags.Verbose && !flags.JSON {
				if _, err := fmt.Fprintf(streams.Err, "%s: project root %s\n", verb, proj.Root); err != nil {
					return err
				}
			}
			res, err := Run(proj, opts)
			if err != nil {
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
	cmd.Flags().StringArrayVar(&opts.Remove, "remove", nil, "drop this recorded source from the manifest (repeatable); the file stays")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// WriteText writes one "<status> <path> (<n> lines)" line for each
// source, one "entry" line for each entry from the survey, then one "<status> <manifest>" line.
func WriteText(w io.Writer, res *Result) error {
	for _, s := range res.Sources {
		unit := "lines"
		if s.Lines == 1 {
			unit = "line"
		}
		if _, err := fmt.Fprintf(w, "%s %s (%d %s)\n", s.Status, s.Path, s.Lines, unit); err != nil {
			return err
		}
	}
	for _, e := range res.Entries {
		if _, err := fmt.Fprintf(w, "entry %s: %s -> %s\n", e.ID, e.File, e.To); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "%s %s\n", res.Manifest, shape.File)
	return err
}

// skipWhy tells, for each Skip* reason, why the walk skipped an entry.
var skipWhy = map[string]string{
	SkipHidden:     "it is hidden",
	SkipSymlink:    "it is a symlink, and lds shape scan does not follow a symlink",
	SkipNotRegular: "it is not a regular file",
	SkipNoMarkdown: "the folder holds no .md file",
}

// WriteWarnings writes one "lds: shape scan: skipped <path>: <why>" line
// for each skipped entry.
func WriteWarnings(w io.Writer, res *Result) error {
	for _, s := range res.Skipped {
		if _, err := fmt.Fprintf(w, "lds: %s: skipped %s: %s\n", verb, s.Path, skipWhy[s.Reason]); err != nil {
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
