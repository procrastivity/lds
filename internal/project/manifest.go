package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/ldserr"
)

// ManifestFile is the project manifest's path below the root (brief,
// decision 2).
const ManifestFile = MarkerDir + "/manifest.yaml"

// BasesDir holds raw templates that embedded history cannot recover.
const BasesDir = MarkerDir + "/bases"

// ManifestVersion is the only manifest schema version this build reads
// and writes.
const ManifestVersion = 1

// CodeManifestInvalid is the failure for a .lds/manifest.yaml that does
// not parse or does not hold a valid manifest.
const CodeManifestInvalid = "validation.manifest"

// HashPrefix is the prefix of every hash in the manifest.
const HashPrefix = "sha256:"

// Manifest records rendered files and raw exports. Rendered files use
// render(template, vars); exports use the raw template with empty vars.
// Both record a rendered hash to detect later edits.
type Manifest struct {
	Version int     `yaml:"version"`
	Files   []Entry `yaml:"files"`
}

// Entry is one rendered file or raw export.
type Entry struct {
	// Path is the file, relative to the project root.
	Path string `yaml:"path" json:"path"`
	// Asset is the template's asset name, such as
	// templates/readme-decisions.md.
	Asset string `yaml:"asset" json:"asset"`
	// Source is the link of the asset chain that gave the template:
	// embedded, default, override or project.
	Source string `yaml:"source" json:"source"`
	// Template is "sha256:<hex>" of the template bytes.
	Template string `yaml:"template" json:"template"`
	// Vars holds the value of every variable of the template.
	Vars map[string]string `yaml:"vars" json:"vars"`
	// Rendered is "sha256:<hex>" of the file as lds wrote it.
	Rendered string `yaml:"rendered" json:"rendered"`
}

var (
	hashValue    = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	validSources = []string{"embedded", "default", "override", "project"}
)

// ParseManifest reads data as a manifest. file names the source in every
// failure, which is a CodeManifestInvalid error.
func ParseManifest(file string, data []byte) (*Manifest, error) {
	fail := func(format string, args ...any) error {
		return ldserr.New(CodeManifestInvalid, file+": "+fmt.Sprintf(format, args...))
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fail("the file is empty; it needs version and files")
		}
		return nil, fail("not a valid manifest: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fail("the file holds more than one YAML document")
	}
	if m.Version != ManifestVersion {
		return nil, fail("version %d is not supported; this lds reads version %d", m.Version, ManifestVersion)
	}
	seen := map[string]bool{}
	for i, e := range m.Files {
		where := fmt.Sprintf("files[%d]", i)
		checkedPath := e.Path
		// Raw project exports live inside .lds/assets, unlike pages.
		// No other entry may address LDS state below .lds/.
		if e.Path == MarkerDir+"/assets/"+e.Asset && len(e.Vars) == 0 && e.Rendered == e.Template {
			checkedPath = e.Asset
		}
		if err := CheckPath(where+".path", checkedPath); err != nil {
			return nil, fail("%v", err)
		}
		if seen[e.Path] {
			return nil, fail("%s: path %q is listed twice", where, e.Path)
		}
		seen[e.Path] = true
		if e.Asset == "" {
			return nil, fail("%s (%s): asset must not be empty", where, e.Path)
		}
		if !slices.Contains(validSources, e.Source) {
			return nil, fail("%s (%s): source %q is not one of %s", where, e.Path, e.Source, strings.Join(validSources, ", "))
		}
		if !hashValue.MatchString(e.Template) {
			return nil, fail("%s (%s): template %q is not sha256:<64 lowercase hex>", where, e.Path, e.Template)
		}
		if !hashValue.MatchString(e.Rendered) {
			return nil, fail("%s (%s): rendered %q is not sha256:<64 lowercase hex>", where, e.Path, e.Rendered)
		}
	}
	return &m, nil
}

// Encode writes m with its entries sorted by path, and each entry's vars
// sorted by name. A multi-line value is a literal block scalar. Encode
// reads its output back and fails when that does not give m again, so a
// written manifest always rebuilds each file exactly. Its errors have no
// verb prefix: the caller adds one.
func (m *Manifest) Encode() ([]byte, error) {
	files := slices.Clone(m.Files)
	slices.SortFunc(files, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })

	str := func(s string) *yaml.Node {
		n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
		if strings.Contains(s, "\n") {
			n.Style = yaml.LiteralStyle
		}
		return n
	}
	pair := func(m *yaml.Node, key string, v *yaml.Node) {
		m.Content = append(m.Content, str(key), v)
	}

	list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, e := range files {
		vars := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		names := make([]string, 0, len(e.Vars))
		for name := range e.Vars {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			pair(vars, name, str(e.Vars[name]))
		}
		if len(names) == 0 {
			vars.Style = yaml.FlowStyle
		}
		entry := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		pair(entry, "path", str(e.Path))
		pair(entry, "asset", str(e.Asset))
		pair(entry, "source", str(e.Source))
		pair(entry, "template", str(e.Template))
		pair(entry, "vars", vars)
		pair(entry, "rendered", str(e.Rendered))
		list.Content = append(list.Content, entry)
	}
	if len(files) == 0 {
		list.Style = yaml.FlowStyle
	}
	top := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	pair(top, "version", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(m.Version)})
	pair(top, "files", list)

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{top}}); err != nil {
		return nil, fmt.Errorf("encoding the manifest: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encoding the manifest: %w", err)
	}
	data := buf.Bytes()

	back, err := ParseManifest(ManifestFile, data)
	if err != nil {
		return nil, fmt.Errorf("the encoded manifest does not parse: %w", err)
	}
	want := &Manifest{Version: m.Version, Files: files}
	if !equalManifest(back, want) {
		return nil, errors.New("the encoded manifest does not read back as written")
	}
	return data, nil
}

// equalManifest compares two manifests, with a nil and an empty vars map
// as equal.
func equalManifest(a, b *Manifest) bool {
	if a.Version != b.Version || len(a.Files) != len(b.Files) {
		return false
	}
	for i := range a.Files {
		if !EqualEntry(a.Files[i], b.Files[i]) {
			return false
		}
	}
	return true
}

// EqualEntry compares two entries, with a nil and an empty vars map as
// equal.
func EqualEntry(a, b Entry) bool {
	if len(a.Vars) == 0 && len(b.Vars) == 0 {
		a.Vars, b.Vars = nil, nil
	}
	return reflect.DeepEqual(a, b)
}

// Merge adds each of the entries to m, or replaces m's entry for the same
// path. It reports whether m changed.
func (m *Manifest) Merge(entries []Entry) bool {
	changed := false
	for _, e := range entries {
		i := slices.IndexFunc(m.Files, func(f Entry) bool { return f.Path == e.Path })
		switch {
		case i < 0:
			m.Files = append(m.Files, e)
			changed = true
		case !EqualEntry(m.Files[i], e):
			m.Files[i] = e
			changed = true
		}
	}
	return changed
}

// Remove takes the entry for path out of m. It reports whether m had one.
func (m *Manifest) Remove(path string) bool {
	i := slices.IndexFunc(m.Files, func(f Entry) bool { return f.Path == path })
	if i < 0 {
		return false
	}
	m.Files = slices.Delete(m.Files, i, i+1)
	return true
}

// UpdatesDir holds the recovery bundles of template and asset updates. A
// bundle is local: git history holds both sides once the update is
// committed, so IgnoreFile keeps the folder out of git.
const UpdatesDir = MarkerDir + "/updates"

// IgnoreFile is the git ignore file in the marker folder. lds adds the
// line IgnoreLine to it and keeps every other line.
const IgnoreFile = MarkerDir + "/.gitignore"

// IgnoreLine is the pattern that keeps UpdatesDir out of git.
const IgnoreLine = "updates/"
