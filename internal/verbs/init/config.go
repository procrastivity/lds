package initverb

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/project"
)

// layerKeyWidth is the width of the widest "<layer>:" key, plus one space:
// the column where every layer value starts, as in lds's own
// .lds/config.yaml.
var layerKeyWidth = func() int {
	w := 0
	for _, name := range project.LayerNames {
		w = max(w, len(name)+1)
	}
	return w + 1
}()

// RenderConfig writes cfg in the layout of lds's hand-written
// .lds/config.yaml: version, tracks, layers and thresholds in that order,
// one flow mapping or the scalar skip for each layer with the values
// aligned, and no tracks.user when the project has no user track.
func RenderConfig(cfg *project.Config) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "version: %d\n", cfg.Version)
	b.WriteString("tracks:\n")
	fmt.Fprintf(&b, "  engineering: %s\n", yamlString(cfg.Tracks.Engineering))
	if cfg.Tracks.User != "" {
		fmt.Fprintf(&b, "  user: %s\n", yamlString(cfg.Tracks.User))
	}
	b.WriteString("layers:\n")
	for _, l := range cfg.Layers {
		key := l.Name + ":"
		fmt.Fprintf(&b, "  %-*s", layerKeyWidth, key)
		switch {
		case l.Skip:
			b.WriteString("skip\n")
		case l.Path != "":
			fmt.Fprintf(&b, "{template: %s, path: %s}\n", yamlString(l.Template), yamlString(l.Path))
		default:
			fmt.Fprintf(&b, "{template: %s}\n", yamlString(l.Template))
		}
	}
	b.WriteString("thresholds:\n")
	fmt.Fprintf(&b, "  code_block_lines: %d\n", cfg.Thresholds.CodeBlockLines)
	fmt.Fprintf(&b, "  table_rows: %d\n", cfg.Thresholds.TableRows)
	fmt.Fprintf(&b, "  list_items: %d\n", cfg.Thresholds.ListItems)
	return []byte(b.String())
}

// plainSafe matches a string that YAML may read as a plain scalar, in
// block and in flow context, when it also resolves to a string.
var plainSafe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)

// yamlString writes s as a YAML scalar that reads back as the string s:
// plain when that is safe, else double-quoted.
func yamlString(s string) string {
	if plainSafe.MatchString(s) {
		var n yaml.Node
		if yaml.Unmarshal([]byte(s), &n) == nil && len(n.Content) == 1 &&
			n.Content[0].Tag == "!!str" && n.Content[0].Value == s {
			return s
		}
	}
	return strconv.Quote(s)
}

// newConfig renders cfg and reads it back with the config loader, so that
// the file init writes is one that every other verb accepts. A mismatch is
// a bug in RenderConfig, not a user error.
func newConfig(file string, cfg *project.Config) ([]byte, *project.Config, error) {
	data := RenderConfig(cfg)
	parsed, err := project.ParseConfig(file, data)
	if err != nil {
		return nil, nil, fmt.Errorf("init: the rendered config does not load: %w", err)
	}
	if !reflect.DeepEqual(parsed, cfg) {
		return nil, nil, fmt.Errorf("init: the rendered config loads as %+v, want %+v", parsed, cfg)
	}
	return data, parsed, nil
}
