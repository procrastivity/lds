//go:build !unix

package safefs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// walk checks each component of parts with Lstat, and refuses a symlink at
// any step. It returns the absolute path of parts. When mustExist is false,
// a missing last component is not an error. This check and the open that
// follows are separate steps, so it is best effort against concurrent
// changes.
func (r *Root) walk(parts []string, mustExist bool) (string, error) {
	cur := r.path
	for i, name := range parts {
		sub := joinParts(parts[:i+1])
		if !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) {
			return "", &fs.PathError{Op: "open", Path: sub, Err: ErrInvalidPath}
		}
		cur = filepath.Join(cur, name)
		info, err := os.Lstat(cur)
		if err != nil {
			if !mustExist && i == len(parts)-1 && errors.Is(err, fs.ErrNotExist) {
				return cur, nil
			}
			return "", &fs.PathError{Op: "open", Path: sub, Err: unwrapPathErr(err)}
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return "", &fs.PathError{Op: "open", Path: sub, Err: ErrSymlink}
		}
		if i < len(parts)-1 && !info.IsDir() {
			return "", &fs.PathError{Op: "open", Path: sub, Err: syscall.ENOTDIR}
		}
	}
	return cur, nil
}

// unwrapPathErr drops the absolute path from an os error, so that the
// caller can name the relative path instead.
func unwrapPathErr(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func (r *Root) open(rel string) (*os.File, error) {
	parts, err := components(rel)
	if err != nil {
		return nil, err
	}
	full, err := r.walk(parts, true)
	if err != nil {
		return nil, err
	}
	return os.Open(full)
}

func (r *Root) mkdirAll(parts []string) error {
	for i := range parts {
		sub := parts[:i+1]
		full, err := r.walk(sub, false)
		if err != nil {
			return err
		}
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			if mkErr := os.Mkdir(full, 0o755); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
				return &fs.PathError{Op: "mkdir", Path: joinParts(sub), Err: unwrapPathErr(mkErr)}
			}
			info, err = os.Lstat(full)
		}
		if err != nil {
			return &fs.PathError{Op: "mkdir", Path: joinParts(sub), Err: unwrapPathErr(err)}
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return &fs.PathError{Op: "mkdir", Path: joinParts(sub), Err: ErrSymlink}
		}
		if !info.IsDir() {
			return &fs.PathError{Op: "mkdir", Path: joinParts(sub), Err: syscall.ENOTDIR}
		}
	}
	return nil
}

func (r *Root) createExclusive(rel string, parts []string, data []byte) error {
	if _, err := r.walk(parts[:len(parts)-1], true); err != nil {
		return err
	}
	full := r.full(rel)
	if info, err := os.Lstat(full); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return &fs.PathError{Op: "create", Path: rel, Err: errors.Join(ErrSymlink, fs.ErrExist)}
	}
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return &fs.PathError{Op: "create", Path: rel, Err: unwrapPathErr(err)}
	}
	if err := writeSyncClose(f, data); err != nil {
		_ = os.Remove(full)
		return &fs.PathError{Op: "write", Path: rel, Err: err}
	}
	return nil
}

func (r *Root) replaceAtomic(rel string, parts []string, data []byte, keepMode bool) error {
	if _, err := r.walk(parts[:len(parts)-1], true); err != nil {
		return err
	}
	dir := r.full(path.Dir(rel))
	full := r.full(rel)
	f, err := os.CreateTemp(dir, "."+parts[len(parts)-1]+".tmp-*")
	if err != nil {
		return &fs.PathError{Op: "create", Path: rel, Err: unwrapPathErr(err)}
	}
	scratch := f.Name()
	if info, err := os.Lstat(full); keepMode && err == nil && info.Mode().IsRegular() {
		if err := f.Chmod(info.Mode().Perm()); err != nil {
			_ = f.Close()
			_ = os.Remove(scratch)
			return &fs.PathError{Op: "chmod", Path: rel, Err: unwrapPathErr(err)}
		}
	}
	if err := writeSyncClose(f, data); err != nil {
		_ = os.Remove(scratch)
		return &fs.PathError{Op: "write", Path: rel, Err: err}
	}
	if err := os.Rename(scratch, full); err != nil {
		_ = os.Remove(scratch)
		return &fs.PathError{Op: "rename", Path: rel, Err: unwrapPathErr(err)}
	}
	return nil
}

// remove removes the last of parts: a regular file, or an empty folder when
// dir is true. The checks and the removal are separate steps, so it is
// best effort against concurrent changes.
func (r *Root) remove(rel string, parts []string, dir bool) error {
	if _, err := r.walk(parts[:len(parts)-1], true); err != nil {
		return err
	}
	full := r.full(rel)
	info, err := os.Lstat(full)
	if err != nil {
		return &fs.PathError{Op: "remove", Path: rel, Err: unwrapPathErr(err)}
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return &fs.PathError{Op: "remove", Path: rel, Err: ErrSymlink}
	case dir && !info.IsDir():
		return &fs.PathError{Op: "remove", Path: rel, Err: syscall.ENOTDIR}
	case !dir && !info.Mode().IsRegular():
		return &fs.PathError{Op: "remove", Path: rel, Err: ErrNotRegular}
	}
	if dir {
		f, err := os.Open(full)
		if err != nil {
			return &fs.PathError{Op: "remove", Path: rel, Err: unwrapPathErr(err)}
		}
		names, err := f.Readdirnames(1)
		_ = f.Close()
		if len(names) > 0 {
			return &fs.PathError{Op: "remove", Path: rel, Err: ErrNotEmpty}
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return &fs.PathError{Op: "remove", Path: rel, Err: unwrapPathErr(err)}
		}
	}
	if err := os.Remove(full); err != nil {
		return &fs.PathError{Op: "remove", Path: rel, Err: unwrapPathErr(err)}
	}
	return nil
}
