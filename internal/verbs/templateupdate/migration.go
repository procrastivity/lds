package templateupdate

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/project"
)

// Operations changes one page's recorded variables before strict rendering.
type Operations struct {
	Rename stringMap  `yaml:"rename,omitempty" json:"rename,omitempty"`
	Remove stringList `yaml:"remove,omitempty" json:"remove,omitempty"`
	Set    stringMap  `yaml:"set,omitempty" json:"set,omitempty"`
}

// YAML normally coerces numbers and booleans into Go strings. Migration
// inputs must instead keep literal string values and variable names.
type stringMap map[string]string

func (m *stringMap) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: expected a string mapping", n.Line)
	}
	for _, item := range n.Content {
		if err := requireString(item); err != nil {
			return err
		}
	}
	return n.Decode((*map[string]string)(m))
}

type stringList []string

func (s *stringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: expected a string list", n.Line)
	}
	for _, item := range n.Content {
		if err := requireString(item); err != nil {
			return err
		}
	}
	return n.Decode((*[]string)(s))
}

func requireString(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
		return fmt.Errorf("line %d: expected a literal string", n.Line)
	}
	return nil
}

func loadMigration(cwd, file string) (map[string]Operations, error) {
	if file == "" {
		return nil, nil
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(cwd, file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Version int                   `yaml:"version"`
		Pages   map[string]Operations `yaml:"pages"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: expected exactly one YAML document", file)
	}
	if doc.Version != 1 || doc.Pages == nil {
		return nil, fmt.Errorf("%s: expected version: 1 and a pages mapping", file)
	}
	for _, rel := range sortedKeys(doc.Pages) {
		if err := project.CheckPath("migration page", rel); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return doc.Pages, nil
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

func (o Operations) apply(original map[string]string) (map[string]string, error) {
	proposed := make(map[string]string, len(original)+len(o.Set))
	maps.Copy(proposed, original)
	removed := map[string]bool{}
	for _, name := range o.Remove {
		if _, ok := original[name]; !ok {
			return nil, fmt.Errorf("remove source %q is not recorded", name)
		}
		if removed[name] {
			return nil, fmt.Errorf("duplicate removal of %q", name)
		}
		if _, ok := o.Rename[name]; ok {
			return nil, fmt.Errorf("%q cannot be removed and renamed", name)
		}
		if _, ok := o.Set[name]; ok {
			return nil, fmt.Errorf("%q cannot be removed and set", name)
		}
		removed[name] = true
		delete(proposed, name)
	}
	for _, from := range sortedKeys(o.Rename) {
		if _, ok := original[from]; !ok {
			return nil, fmt.Errorf("rename source %q is not recorded", from)
		}
		delete(proposed, from)
	}
	for _, from := range sortedKeys(o.Rename) {
		to := o.Rename[from]
		if _, ok := proposed[to]; ok {
			return nil, fmt.Errorf("rename destination %q collides with another variable", to)
		}
		if _, ok := o.Set[to]; ok {
			return nil, fmt.Errorf("%q cannot be renamed into and set", to)
		}
		proposed[to] = original[from]
	}
	for _, name := range sortedKeys(o.Set) {
		proposed[name] = o.Set[name]
	}
	return proposed, nil
}
