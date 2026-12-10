// Package project finds an LDS project's root and loads its
// .lds/config.yaml. Every lds verb that reads a project's documents goes
// through this package, so the root rule and the config schema live in one
// place.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/procrastivity/lds/internal/ldserr"
)

// MarkerDir is the project folder whose presence marks a project root. It
// holds the config, the project asset overrides and the project manifest
// (brief, decision 2).
const MarkerDir = ".lds"

// CodeRootNotFound is the refusal for a start folder, or a --project-root,
// with no MarkerDir.
const CodeRootNotFound = "not-found.project-root"

// FindRoot returns the absolute, symlink-free project root.
//
// When override is set (the --project-root flag), it names the root, and it
// must hold MarkerDir. Otherwise FindRoot walks up from start to the nearest
// ancestor that holds MarkerDir.
//
// The walk-up is an owner decision (brief, decision 2). It deviates from
// toolsmith contract C5.5, which forbids a root inferred from cwd. The
// deviation and its disposition are recorded in
// engineering/implementation/toolsmith-reconcile.md; an lds ADR from the
// shape route will record it as a decision.
func FindRoot(start, override string) (string, error) {
	if override != "" {
		root, err := canonicalDir(override)
		if err != nil {
			return "", ldserr.New(CodeRootNotFound, fmt.Sprintf("--project-root %s: %v", override, err))
		}
		ok, err := hasMarker(root)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", ldserr.New(CodeRootNotFound, fmt.Sprintf("--project-root %s: no %s/ folder in %s", override, MarkerDir, root))
		}
		return root, nil
	}

	dir, err := canonicalDir(start)
	if err != nil {
		return "", ldserr.New(CodeRootNotFound, fmt.Sprintf("start folder %s: %v", start, err))
	}
	for cur := dir; ; {
		ok, err := hasMarker(cur)
		if err != nil {
			return "", err
		}
		if ok {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return "", ldserr.New(CodeRootNotFound, fmt.Sprintf("no %s/ folder in %s or any parent folder; run lds from inside a project, or pass --project-root", MarkerDir, dir))
}

// canonicalDir makes path absolute and resolves its symlinks, and requires
// a directory.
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

// hasMarker reports whether dir holds a MarkerDir folder. A MarkerDir that
// is not a folder does not mark a root. A filesystem error other than "not
// found" is an internal failure.
func hasMarker(dir string) (bool, error) {
	info, err := os.Stat(filepath.Join(dir, MarkerDir))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return false, nil
		}
		return false, fmt.Errorf("project: looking for %s/ in %s: %w", MarkerDir, dir, err)
	}
	return info.IsDir(), nil
}
