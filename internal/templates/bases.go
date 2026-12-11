package templates

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates/history"
)

// SaveBase retains raw template bytes in dir, addressed by SHA-256. Bytes
// available in embedded history need no local copy. Existing bases must
// match their names and are never overwritten.
func SaveBase(root *safefs.Root, dir string, data []byte) error {
	sha := Hash(data)
	if _, ok := ByHash(sha); ok {
		return nil
	}
	if err := root.MkdirAll(dir); err != nil {
		return err
	}
	err := root.CreateExclusive(path.Join(dir, sha), data)
	if !errors.Is(err, fs.ErrExist) {
		return err
	}
	_, ok, err := LoadBase(root, dir, sha)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("template base %s disappeared", sha)
	}
	return nil
}

// LoadBase finds an exact raw template in embedded history or dir. Local
// bytes must hash to sha. A missing base is reported with found=false.
// Symlinks, unreadable files and corrupt bases return an error.
func LoadBase(root *safefs.Root, dir, sha string) (data []byte, found bool, err error) {
	if !history.IsHashName(sha) {
		return nil, false, fmt.Errorf("invalid template hash %q", sha)
	}
	if data, ok := ByHash(sha); ok {
		return data, true, nil
	}
	rel := path.Join(dir, sha)
	info, err := root.Stat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	data, err = root.ReadFile(rel, info.Size())
	if err != nil {
		return nil, false, err
	}
	if Hash(data) != sha {
		return nil, false, fmt.Errorf("template base %s does not match its sha256 name", rel)
	}
	return data, true, nil
}
