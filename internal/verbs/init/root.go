package initverb

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
)

// CodeNestedProject is the refusal for a root with no .lds/ inside a
// folder that holds one: init there would start a project inside another
// project.
const CodeNestedProject = "refusal.nested-project"

// FindRoot returns the absolute, symlink-free folder that init works in
// (init plan, item L): override (the --project-root flag) when it is
// given, else cwd. init does not walk up, because it creates the marker.
// The folder must exist; it need not hold .lds/.
//
// When the folder has no .lds/ but a folder above it has one, FindRoot
// refuses with CodeNestedProject and names that project's root, so that
// init in a subfolder never starts a nested project by accident.
func FindRoot(cwd, override string) (string, error) {
	start, label := cwd, "current folder"
	if override != "" {
		start, label = override, "--project-root"
	}
	root, err := canonicalDir(start)
	if err != nil {
		return "", ldserr.New(project.CodeRootNotFound, fmt.Sprintf("%s %s: %v", label, start, err))
	}

	_, err = os.Lstat(filepath.Join(root, project.MarkerDir))
	switch {
	case err == nil:
		return root, nil
	case !errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("init: looking for %s/ in %s: %w", project.MarkerDir, root, err)
	}

	parent := filepath.Dir(root)
	if parent == root {
		return root, nil
	}
	outer, err := project.FindRoot(parent, "")
	if err != nil {
		var lerr *ldserr.Error
		if errors.As(err, &lerr) && lerr.Code == project.CodeRootNotFound {
			return root, nil
		}
		return "", err
	}
	return "", ldserr.New(CodeNestedProject, fmt.Sprintf(
		"%s is inside the LDS project at %s, which holds %s/; lds init does not start a project inside another one. To init that project, run lds init --project-root %s",
		root, outer, project.MarkerDir, outer))
}

// canonicalDir makes path absolute and resolves its symlinks, and requires
// a folder.
func canonicalDir(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", errors.New("no such folder")
		}
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("not a folder")
	}
	return resolved, nil
}
