// Package assetexport implements raw, create-only exports of shipped assets.
package assetexport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/asset"
	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/surface"
	"github.com/procrastivity/lds/internal/templates"
)

const verb = "asset export"

// Command constructs the export leaf of lds asset.
func Command(streams *iostreams.Streams) *cobra.Command {
	var scope string
	cmd := &cobra.Command{
		Use:   "export <path>",
		Short: "export a raw shipped asset without overwriting a file",
		Long: `Export a shipped default asset as raw bytes. Placeholders are not
substituted. Project and user overrides are never used as the source.

The default scope is project: write .lds/assets/<path> and record the
export in .lds/manifest.yaml. The nearest .lds/ selects the project,
unless --project-root names it.

With --scope user, write $XDG_CONFIG_HOME/lds/<path> and record the export
in $XDG_CONFIG_HOME/lds/manifest.yaml. XDG_CONFIG_HOME defaults to ~/.config.
User exports do not require a project.

Existing files are never overwritten, even if their bytes match.
Only shipped names are accepted, as with lds asset <path>.`,
		Example: "  lds asset export templates/adr-madr-minimal.md\n  lds asset export guide/create.md --scope user",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cliflags.FromContext(cmd.Context())
			result, err := Run(args[0], scope, flags.ProjectRoot)
			if err != nil {
				return err
			}
			if flags.JSON {
				return json.NewEncoder(streams.Out).Encode(result)
			}
			_, err = fmt.Fprintf(streams.Out, "lds asset export: created %s (%s scope)\n", result.File, scope)
			return err
		},
	}
	cmd.Flags().StringVar(&scope, "scope", "project", "export destination: project or user")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// Result identifies the exported bytes and their manifest.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Scope         string `json:"scope"`
	Path          string `json:"path"`
	File          string `json:"file"`
	Source        string `json:"source"`
	SHA256        string `json:"sha256"`
	Manifest      string `json:"manifest"`
}

// Run exports one shipped asset. The project root is discovered only for
// project scope. It loads and validates state before creating the asset.
func Run(name, scope, projectRoot string) (*Result, error) {
	if scope != "project" && scope != "user" {
		return nil, ldserr.New("validation.export-scope", "scope must be project or user")
	}
	r, err := asset.Shipped(name)
	if err != nil {
		switch {
		case errors.Is(err, fs.ErrInvalid), errors.Is(err, fs.ErrPermission):
			return nil, ldserr.New("refusal.unsafe-asset", err.Error())
		case errors.Is(err, fs.ErrNotExist):
			return nil, ldserr.New("not-found.asset", fmt.Sprintf("no shipped asset named %q", name))
		default:
			return nil, err
		}
	}
	var dir, rel, manifestPath, bases string
	if scope == "project" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		dir, err = project.FindRoot(cwd, projectRoot)
		if err != nil {
			return nil, err
		}
		rel, manifestPath, bases = ".lds/assets/"+name, project.ManifestFile, project.BasesDir
	} else {
		dir, err = asset.OverrideDir()
		if err != nil {
			return nil, err
		}
		// The trusted user scope root can be absent on its first export.
		// Below it, safefs refuses symlinks on every path that is written.
		dir, err = filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		rel, manifestPath, bases = name, "manifest.yaml", "bases"
	}
	root, err := safefs.New(dir)
	if err != nil {
		return nil, err
	}
	present, err := scaffold.Probe(root, verb, rel)
	if err != nil {
		return nil, err
	}
	if present {
		return nil, exists(rel)
	}
	m, manifestPresent, err := loadManifest(root, manifestPath)
	if err != nil {
		return nil, err
	}
	sha := templates.Hash(r.Bytes())
	m.Merge([]project.Entry{{
		Path: rel, Asset: name, Source: r.Source.String(),
		Template: project.HashPrefix + sha, Vars: map[string]string{}, Rendered: project.HashPrefix + sha,
	}})
	encoded, err := m.Encode()
	if err != nil {
		return nil, err
	}
	if scope == "user" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	if err := templates.SaveBase(root, bases, r.Bytes()); err != nil {
		return nil, scaffold.WriteError(verb, bases, err)
	}
	if err := root.MkdirAll(path.Dir(rel)); err != nil {
		return nil, scaffold.WriteError(verb, rel, err)
	}
	if err := root.CreateExclusive(rel, r.Bytes()); err != nil {
		if errors.Is(err, fs.ErrExist) && !errors.Is(err, safefs.ErrSymlink) {
			return nil, exists(rel)
		}
		return nil, scaffold.WriteError(verb, rel, err)
	}
	if manifestPresent {
		err = root.ReplaceAtomic(manifestPath, encoded)
	} else {
		err = root.CreateExclusive(manifestPath, encoded)
	}
	if err != nil {
		return nil, fmt.Errorf("%w; created before the failure: %s", scaffold.WriteError(verb, manifestPath, err), rel)
	}
	return &Result{
		SchemaVersion: 1, Scope: scope, Path: name, File: filepath.Join(dir, filepath.FromSlash(rel)),
		Source: r.Source.String(), SHA256: sha, Manifest: filepath.Join(dir, filepath.FromSlash(manifestPath)),
	}, nil
}

func exists(rel string) error {
	return ldserr.New("refusal.export-exists", rel+" already exists; export never overwrites a file")
}

func loadManifest(root *safefs.Root, rel string) (*project.Manifest, bool, error) {
	present, err := scaffold.Probe(root, verb, rel)
	if err != nil {
		return nil, false, err
	}
	if !present {
		return &project.Manifest{Version: project.ManifestVersion}, false, nil
	}
	data, err := root.ReadFile(rel, scaffold.MaxStateBytes)
	if err != nil {
		return nil, true, ldserr.New(project.CodeManifestInvalid, fmt.Sprintf("%s: %v", rel, scaffold.UnwrapPath(err)))
	}
	m, err := project.ParseManifest(filepath.Join(root.Path(), rel), data)
	return m, true, err
}
