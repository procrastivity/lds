//go:build unix

package safefs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

// isSymlinkErr reports the error that an O_NOFOLLOW open gives for a
// symlink: ELOOP on Linux and macOS, EMLINK on FreeBSD.
func isSymlinkErr(err error) bool {
	return errors.Is(err, unix.ELOOP) || errors.Is(err, unix.EMLINK)
}

// openRoot opens the root folder itself.
func (r *Root) openRoot() (*os.File, error) {
	return os.Open(r.path)
}

// open opens rel one component at a time, each relative to the folder
// before it, with O_NOFOLLOW. The no-follow check happens at the open
// itself, so a symlink swapped in during the walk cannot redirect it.
// O_NONBLOCK keeps the open of a FIFO from blocking.
func (r *Root) open(rel string) (*os.File, error) {
	parts, err := components(rel)
	if err != nil {
		return nil, err
	}
	cur, err := r.openRoot()
	if err != nil {
		return nil, err
	}
	for i, name := range parts {
		fd, err := unix.Openat(int(cur.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		_ = cur.Close()
		if isSymlinkErr(err) {
			return nil, &fs.PathError{Op: "open", Path: rel, Err: ErrSymlink}
		}
		if err != nil {
			return nil, &fs.PathError{Op: "open", Path: rel, Err: err}
		}
		cur = os.NewFile(uintptr(fd), r.full(joinParts(parts[:i+1])))
	}
	return cur, nil
}

// openDir opens the folder name in parent with O_NOFOLLOW|O_DIRECTORY. rel
// is the path that error messages name. A symlink is ErrSymlink, and a
// component that is not a folder is ENOTDIR.
func (r *Root) openDir(parent *os.File, name, rel string) (*os.File, error) {
	fd, err := unix.Openat(int(parent.Fd()), name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err == nil {
		return os.NewFile(uintptr(fd), r.full(rel)), nil
	}
	if isSymlinkErr(err) {
		return nil, &fs.PathError{Op: "open", Path: rel, Err: ErrSymlink}
	}
	if errors.Is(err, unix.ENOTDIR) {
		// Some systems report ENOTDIR, not ELOOP, for a symlink opened with
		// O_DIRECTORY|O_NOFOLLOW. Look at the entry itself to tell them apart.
		if isSymlinkAt(parent, name) {
			return nil, &fs.PathError{Op: "open", Path: rel, Err: ErrSymlink}
		}
	}
	return nil, &fs.PathError{Op: "open", Path: rel, Err: err}
}

// openParent opens the folder that holds the last of parts, which must
// exist. The caller closes it.
func (r *Root) openParent(parts []string) (*os.File, error) {
	cur, err := r.openRoot()
	if err != nil {
		return nil, err
	}
	for i, name := range parts[:len(parts)-1] {
		next, err := r.openDir(cur, name, joinParts(parts[:i+1]))
		_ = cur.Close()
		if err != nil {
			return nil, err
		}
		cur = next
	}
	return cur, nil
}

func (r *Root) mkdirAll(parts []string) error {
	cur, err := r.openRoot()
	if err != nil {
		return err
	}
	defer func() { _ = cur.Close() }()
	for i, name := range parts {
		sub := joinParts(parts[:i+1])
		next, err := r.openDir(cur, name, sub)
		if errors.Is(err, fs.ErrNotExist) {
			// A concurrent create (EEXIST) is fine: the reopen below checks
			// what is there now.
			if mkErr := unix.Mkdirat(int(cur.Fd()), name, 0o755); mkErr != nil && !errors.Is(mkErr, unix.EEXIST) {
				return &fs.PathError{Op: "mkdir", Path: sub, Err: mkErr}
			}
			next, err = r.openDir(cur, name, sub)
		}
		if err != nil {
			return err
		}
		_ = cur.Close()
		cur = next
	}
	return nil
}

func (r *Root) createExclusive(rel string, parts []string, data []byte) error {
	parent, err := r.openParent(parts)
	if err != nil {
		return err
	}
	defer func() { _ = parent.Close() }()
	name := parts[len(parts)-1]
	fd, err := unix.Openat(int(parent.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
	if err != nil {
		if errors.Is(err, unix.EEXIST) && isSymlinkAt(parent, name) {
			return &fs.PathError{Op: "create", Path: rel, Err: errors.Join(ErrSymlink, err)}
		}
		return &fs.PathError{Op: "create", Path: rel, Err: err}
	}
	if err := writeSyncClose(os.NewFile(uintptr(fd), r.full(rel)), data); err != nil {
		_ = unix.Unlinkat(int(parent.Fd()), name, 0)
		return &fs.PathError{Op: "write", Path: rel, Err: err}
	}
	return nil
}

func (r *Root) replaceAtomic(rel string, parts []string, data []byte, keepMode bool) error {
	parent, err := r.openParent(parts)
	if err != nil {
		return err
	}
	defer func() { _ = parent.Close() }()
	name := parts[len(parts)-1]
	var perm fs.FileMode
	var st unix.Stat_t
	keep := keepMode && unix.Fstatat(int(parent.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW) == nil && st.Mode&unix.S_IFMT == unix.S_IFREG
	if keep {
		perm = fs.FileMode(st.Mode & 0o777)
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	scratch := "." + name + ".tmp-" + hex.EncodeToString(random[:])
	fd, err := unix.Openat(int(parent.Fd()), scratch, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
	if err != nil {
		return &fs.PathError{Op: "create", Path: path.Join(path.Dir(rel), scratch), Err: err}
	}
	f := os.NewFile(uintptr(fd), scratch)
	if keep {
		// Fchmod, unlike the open's mode, does not apply the umask.
		if err := f.Chmod(perm); err != nil {
			_ = f.Close()
			_ = unix.Unlinkat(int(parent.Fd()), scratch, 0)
			return &fs.PathError{Op: "chmod", Path: rel, Err: err}
		}
	}
	if err := writeSyncClose(f, data); err != nil {
		_ = unix.Unlinkat(int(parent.Fd()), scratch, 0)
		return &fs.PathError{Op: "write", Path: rel, Err: err}
	}
	if err := unix.Renameat(int(parent.Fd()), scratch, int(parent.Fd()), name); err != nil {
		_ = unix.Unlinkat(int(parent.Fd()), scratch, 0)
		return &fs.PathError{Op: "rename", Path: rel, Err: err}
	}
	if err := parent.Sync(); err != nil {
		return &fs.PathError{Op: "sync", Path: rel, Err: err}
	}
	return nil
}

// isSymlinkAt reports whether name in parent is a symlink.
func isSymlinkAt(parent *os.File, name string) bool {
	var st unix.Stat_t
	return unix.Fstatat(int(parent.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW) == nil && st.Mode&unix.S_IFMT == unix.S_IFLNK
}

// remove removes the last of parts from its folder: a regular file, or an
// empty folder when dir is true. The checks use Fstatat with
// AT_SYMLINK_NOFOLLOW in the opened parent. When the entry changes between
// the check and the unlink, unlinkat still never follows a symlink: it
// removes the link itself, or fails on a folder.
func (r *Root) remove(rel string, parts []string, dir bool) error {
	parent, err := r.openParent(parts)
	if err != nil {
		return err
	}
	defer func() { _ = parent.Close() }()
	name := parts[len(parts)-1]
	var st unix.Stat_t
	if err := unix.Fstatat(int(parent.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return &fs.PathError{Op: "remove", Path: rel, Err: err}
	}
	switch mode := st.Mode & unix.S_IFMT; {
	case mode == unix.S_IFLNK:
		return &fs.PathError{Op: "remove", Path: rel, Err: ErrSymlink}
	case dir && mode != unix.S_IFDIR:
		return &fs.PathError{Op: "remove", Path: rel, Err: unix.ENOTDIR}
	case !dir && mode != unix.S_IFREG:
		return &fs.PathError{Op: "remove", Path: rel, Err: ErrNotRegular}
	}
	flags := 0
	if dir {
		flags = unix.AT_REMOVEDIR
	}
	if err := unix.Unlinkat(int(parent.Fd()), name, flags); err != nil {
		if dir && (errors.Is(err, unix.ENOTEMPTY) || errors.Is(err, unix.EEXIST)) {
			err = errors.Join(ErrNotEmpty, err)
		}
		return &fs.PathError{Op: "remove", Path: rel, Err: err}
	}
	return nil
}
