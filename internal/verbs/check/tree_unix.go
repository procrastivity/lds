//go:build unix

package check

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// open opens rel one component at a time, each relative to the folder
// before it, with O_NOFOLLOW. The no-follow check happens at the open
// itself, so a symlink swapped in during the walk cannot redirect it.
func (t *tree) open(rel string) (*os.File, error) {
	cur, err := t.openRoot()
	if err != nil {
		return nil, err
	}
	for _, name := range components(rel) {
		fd, err := unix.Openat(int(cur.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		_ = cur.Close()
		if errors.Is(err, unix.ELOOP) {
			return nil, errSymlink
		}
		if err != nil {
			return nil, &os.PathError{Op: "open", Path: rel, Err: err}
		}
		cur = os.NewFile(uintptr(fd), name)
	}
	return cur, nil
}
