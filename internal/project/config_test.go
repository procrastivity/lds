package project

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/templates"
)

func parseFixture(t *testing.T, name string) (*Config, error) {
	t.Helper()
	file := filepath.Join("testdata", "config", name)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return ParseConfig(file, data)
}

func TestParseConfig_ValidFull(t *testing.T) {
	cfg, err := parseFixture(t, "valid-full.yaml")
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	if cfg.Version != 1 || cfg.Tracks.Engineering != "engineering" || cfg.Tracks.User != "docs" {
		t.Fatalf("version/tracks = %d %+v", cfg.Version, cfg.Tracks)
	}
	if len(cfg.Layers) != len(LayerNames) {
		t.Fatalf("got %d layers, want %d", len(cfg.Layers), len(LayerNames))
	}
	for i, l := range cfg.Layers {
		if l.Name != LayerNames[i] {
			t.Fatalf("layer %d = %q, want %q (display order)", i, l.Name, LayerNames[i])
		}
	}
	want := map[string]string{
		"decisions":      "adr-madr-minimal",
		"product":        "prd-lean",
		"architecture":   "architecture-c4-lite",
		"specs":          "spec-feature",
		"reference":      "reference-cli",
		"behaviors":      "",
		"implementation": "implementation-tech-stack",
	}
	for name, tmpl := range want {
		l, ok := cfg.Layer(name)
		if !ok || l.Template != tmpl || l.Skip != (tmpl == "") {
			t.Fatalf("layer %s = %+v, want template %q", name, l, tmpl)
		}
		if got := cfg.LayerDir(l); got != "engineering/"+name {
			t.Fatalf("LayerDir(%s) = %q", name, got)
		}
	}
	if cfg.Thresholds != (Thresholds{CodeBlockLines: 50, TableRows: 20, ListItems: 10}) {
		t.Fatalf("thresholds = %+v", cfg.Thresholds)
	}
}

// TestLayerNames_MatchCatalog keeps the two lists of layer names equal:
// project keeps its own, because templates must not import project.
func TestLayerNames_MatchCatalog(t *testing.T) {
	if got := templates.Layers(); !slices.Equal(LayerNames, got) {
		t.Fatalf("LayerNames = %v, templates.Layers() = %v; keep them equal, in display order", LayerNames, got)
	}
}

// TestLoadConfig_LdsOwnConfig loads lds's own .lds/config.yaml: every
// template name in it must be in the catalog.
func TestLoadConfig_LdsOwnConfig(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(root); err != nil {
		t.Fatalf("LoadConfig(lds) = %v", err)
	}
}

func TestParseConfig_ValidMinimal(t *testing.T) {
	cfg, err := parseFixture(t, "valid-minimal.yaml")
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	if cfg.Tracks.User != "" {
		t.Fatalf("user track = %q, want none", cfg.Tracks.User)
	}
	if cfg.Thresholds != (Thresholds{DefaultCodeBlockLines, DefaultTableRows, DefaultListItems}) {
		t.Fatalf("thresholds = %+v, want the defaults", cfg.Thresholds)
	}
	b, _ := cfg.Layer("behaviors")
	if b.Template != "behavior-gherkin" || b.Path != "features" || cfg.LayerDir(b) != "features" {
		t.Fatalf("behaviors = %+v, dir %q; want the moved folder", b, cfg.LayerDir(b))
	}
	d, _ := cfg.Layer("decisions")
	if cfg.LayerDir(d) != "eng/decisions" {
		t.Fatalf("decisions dir = %q", cfg.LayerDir(d))
	}
}

func TestParseConfig_Refusals(t *testing.T) {
	tests := []struct {
		file string
		line string // ":N:" expected after the file name, or "" for none
		want string
	}{
		{"bad-version.yaml", ":1:", "version 2 is not supported"},
		{"bad-version-type.yaml", ":1:", "version must be a whole number"},
		{"missing-version.yaml", "", `missing key "version"`},
		{"unknown-key.yaml", ":13:", `unknown key "extra"`},
		{"unknown-track.yaml", ":5:", `unknown track "wiki"`},
		{"missing-engineering.yaml", ":3:", "missing tracks.engineering"},
		{"track-absolute.yaml", ":3:", "must be a clean relative path"},
		{"track-escape.yaml", ":3:", "must be a clean relative path"},
		{"track-unclean.yaml", ":3:", "must be a clean relative path"},
		{"track-overlap.yaml", ":3:", "must not overlap"},
		{"unknown-layer.yaml", ":12:", `unknown layer "features"`},
		{"missing-layer.yaml", ":6:", `missing layer "specs"`},
		{"layer-bad-scalar.yaml", ":11:", "layers.behaviors must be skip or a mapping with template"},
		{"layer-no-template.yaml", ":9:", "layers.specs needs a template"},
		{"layer-bad-template.yaml", ":9:", `layers.specs.template "Spec Feature" is not a template for layer specs; known templates: spec-feature, spec-rfc`},
		{"layer-other-template.yaml", ":6:", `layers.decisions.template "prd-lean" is not a template for layer decisions; known templates: adr-madr-minimal, adr-y-statement, adr-madr-full`},
		{"layer-unknown-key.yaml", ":9:", "unknown key layers.specs.style"},
		{"threshold-zero.yaml", ":15:", "thresholds.table_rows must be greater than 0"},
		{"threshold-type.yaml", ":15:", "thresholds.table_rows must be a whole number"},
		{"threshold-unknown.yaml", ":16:", `unknown threshold "page_lines"`},
		{"empty.yaml", "", "the file is empty"},
		{"not-mapping.yaml", ":1:", "the top level must be a mapping"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			_, err := parseFixture(t, tt.file)
			var lerr *ldserr.Error
			if !errors.As(err, &lerr) {
				t.Fatalf("err = %v, want a structured refusal", err)
			}
			if lerr.Code != CodeConfigInvalid {
				t.Fatalf("code = %q, want %q", lerr.Code, CodeConfigInvalid)
			}
			prefix := filepath.Join("testdata", "config", tt.file)
			if !strings.HasPrefix(lerr.Message, prefix+tt.line) {
				t.Fatalf("message = %q, want prefix %q", lerr.Message, prefix+tt.line)
			}
			if tt.line == "" && strings.HasPrefix(lerr.Message, prefix+":") && !strings.HasPrefix(lerr.Message, prefix+": ") {
				t.Fatalf("message = %q, want no line number", lerr.Message)
			}
			if !strings.Contains(lerr.Message, tt.want) {
				t.Fatalf("message = %q, want it to contain %q", lerr.Message, tt.want)
			}
		})
	}
}

// TestParseConfig_InvalidYAML keeps its inputs inline: the repository's
// check-yaml hook rejects invalid YAML files, even as fixtures.
func TestParseConfig_InvalidYAML(t *testing.T) {
	tests := []struct {
		name, data, line, want string
	}{
		{"syntax error", "version: 1\ntracks: [engineering\n", ":", "not valid YAML"},
		{"duplicate layer", "version: 1\ntracks: {engineering: e}\nlayers:\n  decisions: skip\n  decisions: skip\n", ":5:", `duplicate layer "decisions"`},
		{"duplicate top-level key", "version: 1\nversion: 1\n", ":2:", `duplicate key "version"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseConfig("inline.yaml", []byte(tt.data))
			var lerr *ldserr.Error
			if !errors.As(err, &lerr) || lerr.Code != CodeConfigInvalid {
				t.Fatalf("err = %v, want %s", err, CodeConfigInvalid)
			}
			if !strings.HasPrefix(lerr.Message, "inline.yaml"+tt.line) || !strings.Contains(lerr.Message, tt.want) {
				t.Fatalf("message = %q, want prefix %q and %q", lerr.Message, "inline.yaml"+tt.line, tt.want)
			}
		})
	}
}

func TestLoadConfig_MissingFile(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("testdata", "root", "no-config"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = LoadConfig(root)
	var lerr *ldserr.Error
	if !errors.As(err, &lerr) || lerr.Code != CodeConfigInvalid {
		t.Fatalf("err = %v, want %s", err, CodeConfigInvalid)
	}
	if !strings.Contains(lerr.Message, filepath.Join(root, ".lds", "config.yaml")) || !strings.Contains(lerr.Message, "no config file") {
		t.Fatalf("message = %q, want the file and the reason", lerr.Message)
	}
}
