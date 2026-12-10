// Package scaffold holds the code that the verbs which write pages and
// READMEs share: the safe probe of a path that a verb writes, the index
// of a folder's pages, the README render, and a writer that creates
// files and records them in .lds/manifest.yaml.
//
// A function that names the verb in a message takes the verb's name, such
// as "init", so each verb's messages name that verb.
package scaffold

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// CodeUnsafePath is the refusal for a symlink, or a file that is not what
// the verb expects, on a path that the verb writes.
const CodeUnsafePath = "refusal.unsafe-path"

// CodeTemplateInvalid is the failure for a template, such as a project
// override, with a placeholder that the verb has no value for.
const CodeTemplateInvalid = "validation.template"

// MaxStateBytes is the largest config or manifest that a verb reads.
const MaxStateBytes = 4 << 20

// Probe reports whether the file rel exists. It checks each component on
// its way and does not follow symlinks. A symlink on the way, a component
// that is not a folder, or a file at rel that is not a regular file is a
// CodeUnsafePath refusal that names that path. verb is the verb's name,
// such as "init".
func Probe(root *safefs.Root, verb, rel string) (bool, error) {
	parts := strings.Split(rel, "/")
	for i := range parts {
		cur := strings.Join(parts[:i+1], "/")
		info, err := root.Stat(cur)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return false, nil
		case errors.Is(err, safefs.ErrSymlink):
			return false, unsafePath(cur, symlinkWhy(verb))
		case err != nil:
			return false, err
		}
		last := i == len(parts)-1
		if !last && !info.IsDir() {
			return false, unsafePath(cur, notFolderWhy(verb))
		}
		if last && !info.Mode().IsRegular() {
			return false, unsafePath(cur, "is not a regular file; lds "+verb+" needs a file there")
		}
	}
	return true, nil
}

func symlinkWhy(verb string) string {
	return "is a symlink; lds " + verb + " does not follow a symlink on a path that it writes"
}

func notFolderWhy(verb string) string {
	return "is not a folder; lds " + verb + " needs a folder there"
}

func unsafePath(rel, why string) error {
	return ldserr.New(CodeUnsafePath, rel+" "+why)
}

// UnwrapPath drops a PathError's operation and path, which the caller's
// message already names.
func UnwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// WriteError gives a write failure of the verb its code. A symlink, or a
// file where a folder must be, is a CodeUnsafePath refusal. A file that
// exists already keeps its fs.ErrExist identity, for Writer.CreateFile.
func WriteError(verb, rel string, err error) error {
	var pe *fs.PathError
	at := rel
	if errors.As(err, &pe) && pe.Path != "" {
		at = pe.Path
	}
	switch {
	case errors.Is(err, safefs.ErrSymlink):
		return unsafePath(at, symlinkWhy(verb))
	case errors.Is(err, syscall.ENOTDIR):
		return unsafePath(at, notFolderWhy(verb))
	case errors.Is(err, fs.ErrExist):
		return err
	default:
		return fmt.Errorf("%s: writing %s: %w", verb, rel, UnwrapPath(err))
	}
}

// LoadManifest reads the project's .lds/manifest.yaml. It probes the path
// first, so a symlink on it is a CodeUnsafePath refusal. It reads at most
// MaxStateBytes. The bool reports whether the file exists. When it does
// not, LoadManifest returns an empty manifest of the current version.
// A file that does not read or parse is a project.CodeManifestInvalid
// failure.
func LoadManifest(root *safefs.Root, verb string) (*project.Manifest, bool, error) {
	present, err := Probe(root, verb, project.ManifestFile)
	if err != nil {
		return nil, false, err
	}
	if !present {
		return &project.Manifest{Version: project.ManifestVersion}, false, nil
	}
	file := filepath.Join(root.Path(), filepath.FromSlash(project.ManifestFile))
	data, err := root.ReadFile(project.ManifestFile, MaxStateBytes)
	if err != nil {
		return nil, true, ldserr.New(project.CodeManifestInvalid, fmt.Sprintf("%s: %v", file, UnwrapPath(err)))
	}
	m, err := project.ParseManifest(file, data)
	if err != nil {
		return nil, true, err
	}
	return m, true, nil
}
