// Package safefs reads and writes files below a project root without
// following symlinks.
//
// Every path is relative to the root, with forward slashes; "" is the root
// itself. A path is opened one component at a time. On unix systems each
// component is opened relative to the folder before it, with O_NOFOLLOW, so
// a symlink swapped in during the walk cannot redirect it. On other systems
// the walk checks each component with Lstat first; that check and the open
// are separate steps, so it is best effort against concurrent changes.
package safefs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrSymlink marks a path that safefs would reach only by following a
// symlink, at its last component or at any folder on its way.
var ErrSymlink = errors.New("symlink not followed")

// ErrNotRegular marks a path that ReadFile was asked to read but that is not
// a regular file (a folder, a FIFO, a device).
var ErrNotRegular = errors.New("not a regular file")

// ErrTooLarge marks a file that ReadFile did not return because it is over
// the caller's size limit.
var ErrTooLarge = errors.New("file is over the size limit")

// ErrNotEmpty marks a folder that RemoveEmptyDir did not remove because it
// holds an entry.
var ErrNotEmpty = errors.New("folder is not empty")

// ErrInvalidPath marks a path that is not a clean relative path below the
// root: it is absolute, has an empty, "." or ".." component, or (on systems
// other than unix) a component that is not a local file name.
var ErrInvalidPath = errors.New("not a clean relative path below the root")

// Root is a folder that safefs reads and writes below. Its own path is
// trusted as is: safefs does not check it for symlinks.
type Root struct {
	path string
}

// New returns the Root at dir. dir must be absolute and free of symlinks;
// project.FindRoot returns such a path.
func New(dir string) (*Root, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("safefs: root %q is not an absolute path", dir)
	}
	return &Root{path: filepath.Clean(dir)}, nil
}

// Path returns the root's absolute path.
func (r *Root) Path() string {
	return r.path
}

// Stat returns the file info of rel, without following a symlink at rel.
// It returns ErrSymlink when rel or any folder on its way is a symlink, and
// an fs.ErrNotExist (or ENOTDIR, for a path through a file) error when rel
// does not exist.
func (r *Root) Stat(rel string) (fs.FileInfo, error) {
	f, err := r.open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.Stat()
}

// ReadFile reads the regular file rel. It returns ErrNotRegular when rel is
// not a regular file, and ErrTooLarge when the file has more than limit
// bytes. It never reads more than limit+1 bytes. Symlinks are refused as
// for Stat.
func (r *Root) ReadFile(rel string, limit int64) ([]byte, error) {
	f, err := r.open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "read", Path: rel, Err: ErrNotRegular}
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, &fs.PathError{Op: "read", Path: rel, Err: ErrTooLarge}
	}
	return data, nil
}

// ReadDir lists the folder rel, in the order the system returns. Symlinks
// are refused as for Stat; a symlink inside the folder is listed with
// fs.ModeSymlink in its type, not followed.
func (r *Root) ReadDir(rel string) ([]fs.DirEntry, error) {
	f, err := r.open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.ReadDir(-1)
}

// MkdirAll creates the folder rel and every missing folder on its way, with
// mode 0755 (before the umask). A folder that exists is kept. It returns
// ErrSymlink when a component is a symlink, and an ENOTDIR error when a
// component is not a folder.
func (r *Root) MkdirAll(rel string) error {
	parts, err := components(rel)
	if err != nil {
		return err
	}
	return r.mkdirAll(parts)
}

// SyncDir persists a directory's entries after exclusive file creation or
// MkdirAll. Callers must also sync newly created parent directories before
// relying on recovery files. Symlinks are refused as for ReadDir.
func (r *Root) SyncDir(rel string) error {
	f, err := r.open(rel)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return &fs.PathError{Op: "sync", Path: rel, Err: ErrNotRegular}
	}
	return f.Sync()
}

// CreateExclusive creates the file rel with data, with mode 0644 (before
// the umask), and syncs it to disk. It never changes an existing file: when
// rel exists, the error satisfies errors.Is(err, fs.ErrExist); when rel is
// a symlink, it satisfies both fs.ErrExist and ErrSymlink. The folders on
// the way must exist already (see MkdirAll), and none may be a symlink.
// When a write fails after the file was created, CreateExclusive removes
// the partial file.
func (r *Root) CreateExclusive(rel string, data []byte) error {
	parts, err := components(rel)
	if err != nil {
		return err
	}
	if len(parts) == 0 {
		return &fs.PathError{Op: "create", Path: rel, Err: ErrInvalidPath}
	}
	return r.createExclusive(rel, parts, data)
}

// ReplaceAtomic replaces the file rel with data, so that a reader sees the
// old content or the new content, never a mix. It writes a scratch file in
// the same folder, syncs it, renames it over rel, and then syncs the folder.
// On any failure before the rename it removes the scratch file. The new file
// has mode 0644 (before the umask); the old file's mode is not kept. Use
// ReplaceAtomicKeepMode to keep it.
//
// It overwrites whatever is at rel. Use it, or ReplaceAtomicKeepMode, only
// for:
//   - lds's own state files under .lds/;
//   - a file that lds rendered and that still matches its manifest entry
//     (its bytes hash to the entry's rendered hash), such as a README
//     whose index a verb rebuilds;
//   - a page change that a verb makes on purpose and that the brief
//     decides: `lds new appendix` adds a link to the appendix in its
//     parent page (brief, decision 7). The verb reads the page, keeps all
//     of its bytes, and adds only the link.
//   - an explicitly named page updated by `lds template update`, after
//     hash checks and durable recovery retention. A modified page also
//     requires --force (ADR-0002 and ADR-0006).
//   - a named recorded raw export updated by `lds asset update`, with the
//     same hash checks, force requirement and durable recovery retention.
//
// Never use it for any other change to a page that a person may have
// changed.
//
// The folders on the way must exist, and none may be a symlink. A symlink at
// rel itself is not followed: the rename replaces the link, not its target.
func (r *Root) ReplaceAtomic(rel string, data []byte) error {
	return r.replace(rel, data, false)
}

// ReplaceAtomicKeepMode is ReplaceAtomic, but when rel is a regular file
// the new file gets its permission bits (the umask does not apply to
// them). When rel does not exist, or is not a regular file, the new file
// has mode 0644 (before the umask). The owner and the group are not kept:
// the new file belongs to the user that runs lds. The rules of
// ReplaceAtomic, on the files that it may replace, apply.
func (r *Root) ReplaceAtomicKeepMode(rel string, data []byte) error {
	return r.replace(rel, data, true)
}

// Remove removes the regular file rel. It returns ErrSymlink when rel or
// any folder on its way is a symlink, and ErrNotRegular when rel is a
// folder or another file that is not regular. When rel does not exist, the
// error satisfies errors.Is(err, fs.ErrNotExist). It never removes the
// target of a symlink.
func (r *Root) Remove(rel string) error {
	parts, err := components(rel)
	if err != nil {
		return err
	}
	if len(parts) == 0 {
		return &fs.PathError{Op: "remove", Path: rel, Err: ErrInvalidPath}
	}
	return r.remove(rel, parts, false)
}

// RemoveEmptyDir removes the folder rel when it is empty. It returns
// ErrNotEmpty when the folder holds an entry, ErrSymlink when rel or any
// folder on its way is a symlink, and an ENOTDIR error when rel is not a
// folder. When rel does not exist, the error satisfies
// errors.Is(err, fs.ErrNotExist). It does not remove the root.
func (r *Root) RemoveEmptyDir(rel string) error {
	parts, err := components(rel)
	if err != nil {
		return err
	}
	if len(parts) == 0 {
		return &fs.PathError{Op: "remove", Path: rel, Err: ErrInvalidPath}
	}
	return r.remove(rel, parts, true)
}

func (r *Root) replace(rel string, data []byte, keepMode bool) error {
	parts, err := components(rel)
	if err != nil {
		return err
	}
	if len(parts) == 0 {
		return &fs.PathError{Op: "replace", Path: rel, Err: ErrInvalidPath}
	}
	return r.replaceAtomic(rel, parts, data, keepMode)
}

// components splits rel into its path components. "" and "." are the root.
func components(rel string) ([]string, error) {
	if rel == "" || rel == "." {
		return nil, nil
	}
	if !fs.ValidPath(rel) {
		return nil, &fs.PathError{Op: "open", Path: rel, Err: ErrInvalidPath}
	}
	return strings.Split(rel, "/"), nil
}

// full returns the absolute path of rel, for error messages and file names.
func (r *Root) full(rel string) string {
	return filepath.Join(r.path, filepath.FromSlash(rel))
}

// joinParts joins path components with forward slashes.
func joinParts(parts []string) string {
	return strings.Join(parts, "/")
}

// writeSyncClose writes all of data to f, syncs it and closes it. f is
// closed on every path.
func writeSyncClose(f *os.File, data []byte) error {
	n, err := f.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
