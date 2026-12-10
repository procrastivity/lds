//go:build !unix

package check

import (
	"os"
	"path/filepath"
)

// open walks rel one component at a time and refuses a symlink at any
// step. Without descriptor-relative no-follow opens, this check and the
// open are separate steps, so it is best effort against concurrent changes.
func (t *tree) open(rel string) (*os.File, error) {
	cur := t.root
	for _, name := range components(rel) {
		cur = filepath.Join(cur, name)
		info, err := os.Lstat(cur)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errSymlink
		}
	}
	return os.Open(cur)
}
