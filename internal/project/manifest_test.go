package project

import (
	"slices"
	"strings"
	"testing"
)

func TestManifest_EncodeRoundTrip(t *testing.T) {
	m := &Manifest{Version: 1, Files: []Entry{
		{
			Path: "b/README.md", Asset: "templates/readme-user.md", Source: "embedded",
			Template: HashPrefix + strings.Repeat("1", 64), Rendered: HashPrefix + strings.Repeat("2", 64),
			Vars: map[string]string{
				"index":   "- [A](a.md)\n- [B: c](<b c.md>)",
				"one":     "No pages yet.",
				"quote":   `"x" 'y' #z`,
				"lead":    "  leading spaces\nsecond",
				"trail":   "trailing space \nline",
				"newline": "ends with a newline\n",
				"blank":   "a\n\nb",
				"empty":   "",
				"tab":     "a\tb\nc",
				"unicode": "Diátaxis\n✓",
			},
		},
		{
			Path: "a/README.md", Asset: "templates/readme-engineering.md", Source: "project",
			Template: HashPrefix + strings.Repeat("3", 64), Rendered: HashPrefix + strings.Repeat("4", 64),
			Vars: map[string]string{},
		},
	}}
	data, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseManifest(ManifestFile, data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Files[0].Path != "a/README.md" {
		t.Fatal("entries are not sorted by path")
	}
	for _, e := range m.Files {
		i := slices.IndexFunc(back.Files, func(f Entry) bool { return f.Path == e.Path })
		if i < 0 || !EqualEntry(back.Files[i], e) {
			t.Fatalf("entry %s does not round-trip:\n%s", e.Path, data)
		}
	}
	if !strings.Contains(string(data), "      index: |-\n        - [A](a.md)\n") {
		t.Fatalf("a multi-line value is not a block scalar:\n%s", data)
	}
}

func TestManifest_Remove(t *testing.T) {
	m := &Manifest{Version: 1, Files: []Entry{{Path: "a.md"}, {Path: "b.md"}, {Path: "c.md"}}}
	if !m.Remove("b.md") {
		t.Fatal("Remove(b.md) = false, want true")
	}
	if len(m.Files) != 2 || m.Files[0].Path != "a.md" || m.Files[1].Path != "c.md" {
		t.Fatalf("files = %+v", m.Files)
	}
	if m.Remove("b.md") || m.Remove("d.md") || len(m.Files) != 2 {
		t.Fatalf("Remove of a missing path changed the manifest: %+v", m.Files)
	}
}

func TestManifest_RawExportPaths(t *testing.T) {
	base := Entry{
		Path: ".lds/assets/templates/custom.md", Asset: "templates/custom.md", Source: "embedded",
		Template: HashPrefix + strings.Repeat("1", 64), Rendered: HashPrefix + strings.Repeat("1", 64),
	}
	for _, test := range []struct {
		name   string
		change func(*Entry)
		valid  bool
	}{
		{"raw export", func(*Entry) {}, true},
		{"state file", func(e *Entry) { e.Path = ".lds/config.yaml" }, false},
		{"different asset", func(e *Entry) { e.Asset = "templates/other.md" }, false},
		{"rendered output", func(e *Entry) { e.Rendered = HashPrefix + strings.Repeat("2", 64) }, false},
		{"variables", func(e *Entry) { e.Vars = map[string]string{"title": "Custom"} }, false},
		{"escape", func(e *Entry) { e.Path = ".lds/assets/../config.yaml"; e.Asset = "../config.yaml" }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := base
			test.change(&e)
			m := Manifest{Version: ManifestVersion, Files: []Entry{e}}
			_, err := m.Encode()
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v, error=%v", test.valid, err)
			}
		})
	}
}
