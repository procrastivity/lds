package templates

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	rootassets "github.com/procrastivity/lds/assets"
	"github.com/procrastivity/lds/internal/templates/history"
)

// templatesDir is the asset folder of the templates. Its skills/ folder
// holds the harness projection, not templates (init plan item G), and the
// history does not cover it.
const (
	templatesDir = "templates"
	skillsDir    = "templates/skills"
)

// Hash returns the sha256 of data in lowercase hex, the form that ByHash
// and history.lock use.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

var current = sync.OnceValues(func() (map[string][]byte, error) {
	out := map[string][]byte{}
	err := walkCurrent(func(_ string, data []byte) {
		out[Hash(data)] = data
	})
	return out, err
})

// walkCurrent calls fn with the asset name and the bytes of every embedded
// template, in name order. It skips templates/skills/.
func walkCurrent(fn func(name string, data []byte)) error {
	return fs.WalkDir(rootassets.FS, templatesDir, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name == skillsDir {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(path.Base(name), ".") {
			return nil
		}
		data, err := rootassets.FS.ReadFile(name)
		if err != nil {
			return err
		}
		fn(name, data)
		return nil
	})
}

// ByHash returns the template bytes with the given sha256, in lowercase
// hex with no "sha256:" prefix: a current embedded template or a retired
// version from the history. It is how a merge base is rebuilt (brief,
// decision 2). A user or project override is never found here.
func ByHash(sha string) ([]byte, bool) {
	if !history.IsHashName(sha) {
		return nil, false
	}
	cur, err := current()
	if err == nil {
		if data, ok := cur[sha]; ok {
			return slices.Clone(data), true
		}
	}
	return history.File(sha)
}
