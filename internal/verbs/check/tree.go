package check

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
)

// maxPageBytes is the largest page check reads. A larger page is skipped.
const maxPageBytes = 1 << 20

// errSymlink marks a path that check would reach only by following a
// symlink. check never follows one, so a link cannot lead it out of the
// project.
var errSymlink = errors.New("symlink not followed")

// tree reads files below the project root without following symlinks.
// Paths are relative to the root, with forward slashes; "" is the root.
type tree struct {
	root string
}

// stat returns the file info of rel. It returns errSymlink when rel or any
// folder on its way is a symlink, and an fs.ErrNotExist (or ENOTDIR) error
// when it does not exist.
func (t *tree) stat(rel string) (fs.FileInfo, error) {
	f, err := t.open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.Stat()
}

// readFile reads the regular file rel, up to maxPageBytes+1 bytes.
func (t *tree) readFile(rel string) ([]byte, error) {
	f, err := t.open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	return io.ReadAll(io.LimitReader(f, maxPageBytes+1))
}

var errNotRegular = errors.New("not a regular file")

// readDir lists the folder rel.
func (t *tree) readDir(rel string) ([]fs.DirEntry, error) {
	f, err := t.open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.ReadDir(-1)
}

// components splits rel into its path components.
func components(rel string) []string {
	if rel == "" || rel == "." {
		return nil
	}
	return strings.Split(rel, "/")
}

// openRoot opens the project root itself. project.FindRoot already
// resolved its symlinks.
func (t *tree) openRoot() (*os.File, error) {
	return os.Open(t.root)
}
