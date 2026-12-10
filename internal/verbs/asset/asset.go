// Package asset implements `lds asset <path>`: it prints one shipped asset,
// such as a template, through the asset chain (C5.1), and names the link of
// the chain that supplied it. stdout carries the bytes unchanged, so the
// output is safe to pipe; the source goes to stderr, or into the --json
// value.
package asset

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/spf13/cobra"

	assetchain "github.com/procrastivity/lds/internal/asset"
	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/surface"
)

// CodeNotFound is the failure for a name that lds does not ship.
const CodeNotFound = "not-found.asset"

// CodeUnsafe is the refusal for an unsafe name, a symlink or a file that is
// not a regular file in the project copy, or a permission error (C5.5).
const CodeUnsafe = "refusal.unsafe-asset"

const long = `Print one shipped asset, such as a template, on stdout. The bytes are
not changed.

lds looks for <path> in this order, and uses the first copy it finds:

  1. the project copy: <root>/.lds/assets/<path>
  2. the user copy: $XDG_CONFIG_HOME/lds/<path> (default ~/.config/lds)
  3. the installed copy: <prefix>/share/lds/assets/<path>
  4. the copy embedded in the lds binary

Only names that lds ships resolve. A project or user copy can replace a
shipped asset, but it cannot add a name.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. Use --project-root to name the root. When no folder
holds .lds/, lds skips the project copy.

One line on stderr names the source: "asset: <path>: <source> <file>".
The source is project, override, default or embedded. An embedded asset
has no file. With --json, stdout is one JSON value with the path, the
source, the file, the sha256 of the bytes and the content, and stderr
is empty.

An unknown name fails with not-found.asset. An unsafe name, a symlink
or a file that is not a regular file below .lds/assets/, or a
permission error refuses with refusal.unsafe-asset.`

// Command constructs the `lds asset` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "asset <path>",
		Short:   "print a shipped asset, such as a template, and name its source",
		Long:    long,
		Example: "  lds asset templates/readme-decisions.md",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cliflags.FromContext(cmd.Context())
			name := args[0]

			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			root, err := FindRoot(cwd, flags.ProjectRoot)
			if err != nil {
				return err
			}
			r, err := Resolve(root, name)
			if err != nil {
				return err
			}

			if flags.JSON {
				return WriteJSON(streams.Out, name, r)
			}
			if flags.Verbose {
				if err := writeRoot(streams.Err, root); err != nil {
					return err
				}
			}
			return WriteText(streams.Out, streams.Err, name, r)
		},
	}
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// FindRoot returns the project root for the asset read, or "" when there is
// no project.
//
// The root rule is the one `check` uses (brief, decision 2; init plan, item
// M): --project-root when it is given, and a bad value is a refusal;
// otherwise the walk-up from cwd to the nearest folder that holds .lds/.
// The walk-up infers a root from cwd, which toolsmith contract C5.5
// forbids. That deviation, and its disposition, is recorded in
// engineering/implementation/toolsmith-reconcile.md (the v1.8 review, "C5.5:
// the walk-up root in check"). Unlike `check`, a walk-up that finds no
// project is not a refusal: the asset then resolves without the project
// layer.
func FindRoot(cwd, override string) (string, error) {
	root, err := project.FindRoot(cwd, override)
	if err == nil {
		return root, nil
	}
	var lerr *ldserr.Error
	if override == "" && errors.As(err, &lerr) && lerr.Code == project.CodeRootNotFound {
		return "", nil
	}
	return "", err
}

// Resolve resolves name through the asset chain, with the project layer at
// root when root is not empty. It always goes through ResolveIn, also with
// no root, so that only shipped names resolve.
func Resolve(root, name string) (assetchain.Resolved, error) {
	r, err := assetchain.ResolveIn(root, name)
	if err != nil {
		return assetchain.Resolved{}, mapError(name, err)
	}
	return r, nil
}

// mapError gives each ResolveIn failure its code. An error of any other
// kind is returned as it is, and so reports as an internal failure.
func mapError(name string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ldserr.New(CodeNotFound, fmt.Sprintf("no shipped asset named %q", name))
	case errors.Is(err, fs.ErrInvalid), errors.Is(err, fs.ErrPermission):
		return ldserr.New(CodeUnsafe, fmt.Sprintf("refusing asset %q: %s", name, reason(err)))
	default:
		return err
	}
}

// reason is err's text without the chain's own "asset: " prefix and
// without a trailing ": invalid argument", which says nothing to the user.
// ResolveIn's text names the file when it knows it.
func reason(err error) string {
	msg := strings.TrimPrefix(err.Error(), "asset: ")
	return strings.TrimSuffix(msg, ": "+fs.ErrInvalid.Error())
}

// WriteText writes the asset's bytes, unchanged, to out, then one source
// line to errw: "asset: <name>: <source> <file>", with no file for an
// embedded asset.
func WriteText(out, errw io.Writer, name string, r assetchain.Resolved) error {
	if _, err := out.Write(r.Bytes()); err != nil {
		return err
	}
	line := fmt.Sprintf("asset: %s: %s", name, r.Source)
	if r.Path != "" {
		line += " " + r.Path
	}
	_, err := fmt.Fprintln(errw, line)
	return err
}

// writeRoot is the -v line: the project root, or that there is none.
func writeRoot(errw io.Writer, root string) error {
	if root == "" {
		_, err := fmt.Fprintln(errw, "asset: no project root; the project copy is skipped")
		return err
	}
	_, err := fmt.Fprintf(errw, "asset: project root %s\n", root)
	return err
}

// Payload is the --json value.
type Payload struct {
	SchemaVersion int    `json:"schemaVersion"`
	Path          string `json:"path"`
	Source        string `json:"source"`
	// File is the file the bytes came from; empty for an embedded asset.
	File string `json:"file"`
	// SHA256 is the lowercase hex sha256 of the bytes.
	SHA256  string `json:"sha256"`
	Content string `json:"content"`
}

// NewPayload builds the --json value for r.
func NewPayload(name string, r assetchain.Resolved) Payload {
	sum := sha256.Sum256(r.Bytes())
	return Payload{
		SchemaVersion: 1,
		Path:          name,
		Source:        r.Source.String(),
		File:          r.Path,
		SHA256:        hex.EncodeToString(sum[:]),
		Content:       string(r.Bytes()),
	}
}

// WriteJSON writes the --json value for r as one JSON value.
func WriteJSON(w io.Writer, name string, r assetchain.Resolved) error {
	b, err := json.Marshal(NewPayload(name, r))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(b))
	return err
}
