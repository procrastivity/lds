package shape

import (
	"fmt"
	"path/filepath"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
)

// Read reads the shape manifest's bytes, at most scaffold.MaxStateBytes.
// It probes the path first, so a symlink on it is a
// scaffold.CodeUnsafePath refusal; verb names the verb in that message.
// The bool reports whether the file exists; when it does not, the bytes
// are nil. A file that does not read is a CodeManifestInvalid failure.
func Read(root *safefs.Root, verb string) ([]byte, bool, error) {
	present, err := scaffold.Probe(root, verb, File)
	if err != nil || !present {
		return nil, false, err
	}
	data, err := root.ReadFile(File, scaffold.MaxStateBytes)
	if err != nil {
		return nil, true, ldserr.New(CodeManifestInvalid, fmt.Sprintf("%s: %v", fullPath(root), scaffold.UnwrapPath(err)))
	}
	return data, true, nil
}

// Load reads and parses the shape manifest, as Read does. When the file
// does not exist, it returns an empty manifest of the current version and
// false.
func Load(root *safefs.Root, verb string) (*Manifest, bool, error) {
	data, present, err := Read(root, verb)
	if err != nil {
		return nil, present, err
	}
	if !present {
		return &Manifest{Version: Version, Sources: map[string]Source{}}, false, nil
	}
	m, err := Parse(fullPath(root), data)
	if err != nil {
		return nil, true, err
	}
	return m, true, nil
}

// fullPath is the manifest's absolute path, for messages.
func fullPath(root *safefs.Root) string {
	return filepath.Join(root.Path(), filepath.FromSlash(File))
}
