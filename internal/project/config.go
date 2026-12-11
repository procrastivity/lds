package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/templates"
)

// ConfigFile is the config's path below the project root, with forward
// slashes.
const ConfigFile = MarkerDir + "/config.yaml"

// CodeConfigInvalid is the refusal for a missing, unreadable or invalid
// .lds/config.yaml.
const CodeConfigInvalid = "validation.config"

// ConfigVersion is the only config schema version this build reads.
const ConfigVersion = 1

// LayerNames lists the seven engineering layers in display order (brief,
// decision 3). The layer name is also its default folder name below the
// engineering track root.
var LayerNames = []string{
	"decisions",
	"product",
	"architecture",
	"specs",
	"reference",
	"behaviors",
	"implementation",
}

// Default thresholds for the advisory size findings (brief, decision 7).
const (
	DefaultCodeBlockLines = 50
	DefaultTableRows      = 20
	DefaultListItems      = 10
)

// Config is a parsed, validated .lds/config.yaml. Every path in it is
// relative to the project root, clean, and uses forward slashes.
type Config struct {
	Version    int
	Tracks     Tracks
	Layers     []Layer // in LayerNames order, one per layer
	Thresholds Thresholds
}

// Tracks names the two track roots.
type Tracks struct {
	// Engineering is the engineering track root. It is required.
	Engineering string
	// User is the user track root, or "" when the project has no user
	// track.
	User string
}

// Layer is one engineering layer's selection.
type Layer struct {
	Name string
	// Skip is true when the project does not use the layer.
	Skip bool
	// Template names the selected template, without an extension: one of
	// templates.Options for the layer. It is empty when Skip is true.
	Template string
	// Path is the layer folder's location below the project root, when the
	// config moves it (brief, decision 3). It is empty for the default
	// location; use Config.LayerDir for the effective folder.
	Path string
}

// Thresholds are the "at or above" limits for the advisory size findings.
type Thresholds struct {
	CodeBlockLines int
	TableRows      int
	ListItems      int
}

// Layer returns the named layer's selection, and false for an unknown name.
func (c *Config) Layer(name string) (Layer, bool) {
	for _, l := range c.Layers {
		if l.Name == name {
			return l, true
		}
	}
	return Layer{}, false
}

// LayerDir returns the layer's folder below the project root: its Path
// when the config sets one, else <engineering root>/<name>.
func (c *Config) LayerDir(l Layer) string {
	if l.Path != "" {
		return l.Path
	}
	return path.Join(c.Tracks.Engineering, l.Name)
}

// OtherName is the folder name of the fallback folder in each track
// (ADR-0007): <track root>/other.
const OtherName = "other"

// OtherDirs returns the fallback folders of the tracks: the engineering
// one, then the user one when the config has a user track.
func (c *Config) OtherDirs() []string {
	dirs := []string{path.Join(c.Tracks.Engineering, OtherName)}
	if c.Tracks.User != "" {
		dirs = append(dirs, path.Join(c.Tracks.User, OtherName))
	}
	return dirs
}

// InOther reports whether rel is below a fallback folder. Such a page is
// history, not a layer page, so no layer or template rule applies to it.
func (c *Config) InOther(rel string) bool {
	for _, d := range c.OtherDirs() {
		if strings.HasPrefix(rel, d+"/") {
			return true
		}
	}
	return false
}

// LoadConfig reads and validates root's .lds/config.yaml. Every failure is
// a CodeConfigInvalid refusal that names the file and the reason.
func LoadConfig(root string) (*Config, error) {
	file := filepath.Join(root, filepath.FromSlash(ConfigFile))
	data, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ldserr.New(CodeConfigInvalid, fmt.Sprintf("%s: no config file; the %s/ folder needs a config.yaml", file, MarkerDir))
		}
		return nil, ldserr.New(CodeConfigInvalid, fmt.Sprintf("%s: %v", file, err))
	}
	return ParseConfig(file, data)
}

// ParseConfig validates data as a config. file names the source in every
// refusal message.
func ParseConfig(file string, data []byte) (*Config, error) {
	p := parser{file: file}
	cfg, err := p.parse(data)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

type parser struct {
	file string
}

func (p parser) fail(n *yaml.Node, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	if n != nil && n.Line > 0 {
		return ldserr.New(CodeConfigInvalid, fmt.Sprintf("%s:%d: %s", p.file, n.Line, msg))
	}
	return ldserr.New(CodeConfigInvalid, fmt.Sprintf("%s: %s", p.file, msg))
}

var yamlLine = regexp.MustCompile(`^yaml: line (\d+): (.*)$`)

func (p parser) parse(data []byte) (*Config, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		msg := err.Error()
		if m := yamlLine.FindStringSubmatch(msg); m != nil {
			return nil, ldserr.New(CodeConfigInvalid, fmt.Sprintf("%s:%s: not valid YAML: %s", p.file, m[1], m[2]))
		}
		return nil, p.fail(nil, "not valid YAML: %s", strings.TrimPrefix(msg, "yaml: "))
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return nil, p.fail(nil, "the file is empty; it needs version, tracks and layers")
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, p.fail(top, "the top level must be a mapping")
	}

	cfg := &Config{Thresholds: Thresholds{
		CodeBlockLines: DefaultCodeBlockLines,
		TableRows:      DefaultTableRows,
		ListItems:      DefaultListItems,
	}}
	seen := map[string]bool{}
	err := eachPair(top, func(key string, k, v *yaml.Node) error {
		if seen[key] {
			return p.fail(k, "duplicate key %q", key)
		}
		seen[key] = true
		switch key {
		case "version":
			n, err := p.positiveInt(v, "version")
			if err != nil {
				return err
			}
			if n != ConfigVersion {
				return p.fail(v, "version %d is not supported; this lds reads version %d", n, ConfigVersion)
			}
			cfg.Version = n
		case "tracks":
			return p.tracks(v, &cfg.Tracks)
		case "layers":
			layers, err := p.layers(v)
			if err != nil {
				return err
			}
			cfg.Layers = layers
		case "thresholds":
			return p.thresholds(v, &cfg.Thresholds)
		default:
			return p.fail(k, "unknown key %q; known keys: version, tracks, layers, thresholds", key)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, required := range []string{"version", "tracks", "layers"} {
		if !seen[required] {
			return nil, p.fail(nil, "missing key %q", required)
		}
	}
	if err := p.crossCheck(top, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// eachPair calls fn for each key/value pair of a mapping node.
func eachPair(m *yaml.Node, fn func(key string, k, v *yaml.Node) error) error {
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if err := fn(k.Value, k, v); err != nil {
			return err
		}
	}
	return nil
}

func (p parser) positiveInt(v *yaml.Node, name string) (int, error) {
	var n int
	if v.Kind != yaml.ScalarNode || v.Tag != "!!int" || v.Decode(&n) != nil {
		return 0, p.fail(v, "%s must be a whole number", name)
	}
	if n <= 0 {
		return 0, p.fail(v, "%s must be greater than 0", name)
	}
	return n, nil
}

func (p parser) str(v *yaml.Node, name string) (string, error) {
	if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
		return "", p.fail(v, "%s must be a string", name)
	}
	if v.Value == "" {
		return "", p.fail(v, "%s must not be empty", name)
	}
	return v.Value, nil
}

// relPath requires a clean, relative path below the project root, with
// forward slashes.
func (p parser) relPath(v *yaml.Node, name string) (string, error) {
	s, err := p.str(v, name)
	if err != nil {
		return "", err
	}
	if err := CheckPath(name, s); err != nil {
		return "", p.fail(v, "%s", err.Error())
	}
	return s, nil
}

// CheckPath applies the config's rule for a track or layer path to s: a
// clean relative path inside the project root, with forward slashes, and
// not inside MarkerDir. name labels s in the error, such as
// "tracks.user" or a flag name. init uses it to check its flags by the
// loader's rule.
func CheckPath(name, s string) error {
	if s == "" {
		return fmt.Errorf("%s must not be empty", name)
	}
	if strings.ContainsAny(s, "\\\x00") || path.Clean(s) != s || !filepath.IsLocal(filepath.FromSlash(s)) || s == "." {
		return fmt.Errorf("%s %q must be a clean relative path inside the project root, such as \"engineering\"", name, s)
	}
	if s == MarkerDir || strings.HasPrefix(s, MarkerDir+"/") {
		return fmt.Errorf("%s %q must not be inside %s/", name, s, MarkerDir)
	}
	return nil
}

// Overlaps reports whether one clean relative path is the other or lies
// inside it. Two track roots must not overlap.
func Overlaps(a, b string) bool {
	return overlaps(a, b)
}

func (p parser) tracks(v *yaml.Node, t *Tracks) error {
	if v.Kind != yaml.MappingNode {
		return p.fail(v, "tracks must be a mapping with engineering and, optionally, user")
	}
	seen := map[string]bool{}
	err := eachPair(v, func(key string, k, val *yaml.Node) error {
		if seen[key] {
			return p.fail(k, "duplicate key tracks.%s", key)
		}
		seen[key] = true
		switch key {
		case "engineering":
			s, err := p.relPath(val, "tracks.engineering")
			if err != nil {
				return err
			}
			t.Engineering = s
		case "user":
			s, err := p.relPath(val, "tracks.user")
			if err != nil {
				return err
			}
			t.User = s
		default:
			return p.fail(k, "unknown track %q; known tracks: engineering, user", key)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !seen["engineering"] {
		return p.fail(v, "missing tracks.engineering")
	}
	if t.User != "" && overlaps(t.Engineering, t.User) {
		return p.fail(v, "tracks.engineering %q and tracks.user %q must not overlap", t.Engineering, t.User)
	}
	return nil
}

func (p parser) layers(v *yaml.Node) ([]Layer, error) {
	if v.Kind != yaml.MappingNode {
		return nil, p.fail(v, "layers must be a mapping from layer name to a template or skip")
	}
	byName := map[string]Layer{}
	err := eachPair(v, func(key string, k, val *yaml.Node) error {
		if !isLayer(key) {
			return p.fail(k, "unknown layer %q; known layers: %s", key, strings.Join(LayerNames, ", "))
		}
		if _, dup := byName[key]; dup {
			return p.fail(k, "duplicate layer %q", key)
		}
		l, err := p.layer(key, val)
		if err != nil {
			return err
		}
		byName[key] = l
		return nil
	})
	if err != nil {
		return nil, err
	}
	var out []Layer
	for _, name := range LayerNames {
		l, ok := byName[name]
		if !ok {
			return nil, p.fail(v, "missing layer %q; give every layer a template or skip", name)
		}
		out = append(out, l)
	}
	return out, nil
}

func (p parser) layer(name string, v *yaml.Node) (Layer, error) {
	l := Layer{Name: name}
	if v.Kind == yaml.ScalarNode {
		if v.Tag == "!!str" && v.Value == "skip" {
			l.Skip = true
			return l, nil
		}
		return l, p.fail(v, "layers.%s must be skip or a mapping with template", name)
	}
	if v.Kind != yaml.MappingNode {
		return l, p.fail(v, "layers.%s must be skip or a mapping with template", name)
	}
	seen := map[string]bool{}
	err := eachPair(v, func(key string, k, val *yaml.Node) error {
		if seen[key] {
			return p.fail(k, "duplicate key layers.%s.%s", name, key)
		}
		seen[key] = true
		switch key {
		case "template":
			s, err := p.str(val, "layers."+name+".template")
			if err != nil {
				return err
			}
			if !templates.Known(name, s) {
				return p.fail(val, "layers.%s.template %q is not a template for layer %s; known templates: %s", name, s, name, strings.Join(templates.Options(name), ", "))
			}
			l.Template = s
		case "path":
			s, err := p.relPath(val, "layers."+name+".path")
			if err != nil {
				return err
			}
			l.Path = s
		default:
			return p.fail(k, "unknown key layers.%s.%s; known keys: template, path", name, key)
		}
		return nil
	})
	if err != nil {
		return l, err
	}
	if l.Template == "" {
		return l, p.fail(v, "layers.%s needs a template, or the value skip", name)
	}
	return l, nil
}

func (p parser) thresholds(v *yaml.Node, t *Thresholds) error {
	if v.Kind != yaml.MappingNode {
		return p.fail(v, "thresholds must be a mapping")
	}
	seen := map[string]bool{}
	return eachPair(v, func(key string, k, val *yaml.Node) error {
		if seen[key] {
			return p.fail(k, "duplicate key thresholds.%s", key)
		}
		seen[key] = true
		var dst *int
		switch key {
		case "code_block_lines":
			dst = &t.CodeBlockLines
		case "table_rows":
			dst = &t.TableRows
		case "list_items":
			dst = &t.ListItems
		default:
			return p.fail(k, "unknown threshold %q; known thresholds: code_block_lines, table_rows, list_items", key)
		}
		n, err := p.positiveInt(val, "thresholds."+key)
		if err != nil {
			return err
		}
		*dst = n
		return nil
	})
}

// crossCheck validates rules that span keys: a moved layer folder must not
// sit inside the user track.
func (p parser) crossCheck(top *yaml.Node, cfg *Config) error {
	if cfg.Tracks.User == "" {
		return nil
	}
	for _, l := range cfg.Layers {
		if l.Path != "" && overlaps(l.Path, cfg.Tracks.User) {
			return p.fail(top, "layers.%s.path %q must not overlap tracks.user %q", l.Name, l.Path, cfg.Tracks.User)
		}
	}
	return nil
}

func isLayer(name string) bool {
	for _, n := range LayerNames {
		if n == name {
			return true
		}
	}
	return false
}

// overlaps reports whether one clean relative path is the other or lies
// inside it.
func overlaps(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}
