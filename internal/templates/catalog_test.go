package templates

import (
	"slices"
	"testing"
)

func TestLayers_DisplayOrder(t *testing.T) {
	want := []string{"decisions", "product", "architecture", "specs", "reference", "behaviors", "implementation"}
	if got := Layers(); !slices.Equal(got, want) {
		t.Fatalf("Layers() = %v, want %v", got, want)
	}
}

func TestCatalog(t *testing.T) {
	tests := []struct {
		layer   string
		options []string
		def     string // "" means skip
	}{
		{"decisions", []string{"adr-madr-minimal", "adr-y-statement", "adr-madr-full"}, "adr-madr-minimal"},
		{"product", []string{"prd-lean", "prd-epic-based"}, "prd-lean"},
		{"architecture", []string{"architecture-c4-lite", "architecture-arc42"}, "architecture-c4-lite"},
		{"specs", []string{"spec-feature", "spec-rfc"}, "spec-feature"},
		{"reference", []string{"reference-cli", "reference-config", "reference-error-catalog"}, "reference-cli"},
		{"behaviors", []string{"behavior-gherkin"}, ""},
		{"implementation", []string{"implementation-tech-stack"}, "implementation-tech-stack"},
	}
	for _, tt := range tests {
		t.Run(tt.layer, func(t *testing.T) {
			if got := Options(tt.layer); !slices.Equal(got, tt.options) {
				t.Fatalf("Options = %v, want %v", got, tt.options)
			}
			name, skip := Default(tt.layer)
			if name != tt.def || skip != (tt.def == "") {
				t.Fatalf("Default = %q, %v; want %q", name, skip, tt.def)
			}
			if tt.def != "" && !Known(tt.layer, tt.def) {
				t.Fatalf("the default %q is not Known", tt.def)
			}
			for _, o := range tt.options {
				if !Known(tt.layer, o) {
					t.Fatalf("Known(%q, %q) = false", tt.layer, o)
				}
			}
			if Known(tt.layer, Skip) {
				t.Fatalf("Known(%q, skip) = true; skip is not a template", tt.layer)
			}
		})
	}
}

func TestCatalog_Unknown(t *testing.T) {
	if got := Options("features"); got != nil {
		t.Fatalf("Options(unknown) = %v, want nil", got)
	}
	if name, skip := Default("features"); name != "" || skip {
		t.Fatalf("Default(unknown) = %q, %v", name, skip)
	}
	if Known("features", "behavior-gherkin") {
		t.Fatal("Known accepts an unknown layer")
	}
	if Known("decisions", "prd-lean") {
		t.Fatal("Known accepts another layer's template")
	}
	if Known("decisions", "") {
		t.Fatal("Known accepts an empty name")
	}
}

// Options returns a copy, so a caller cannot change the catalog.
func TestOptions_Copy(t *testing.T) {
	Options("decisions")[0] = "changed"
	if Options("decisions")[0] != "adr-madr-minimal" {
		t.Fatal("Options shares the catalog's slice")
	}
}

// TestUnported pins the page templates that have no file yet. Every page
// template ships with the `new` plan; this list must shrink to nothing.
// See engineering/implementation/backlog.md, item "Port the page
// templates". When you port one, remove it here.
func TestUnported(t *testing.T) {
	want := []string{
		"adr-madr-minimal", "adr-y-statement", "adr-madr-full",
		"prd-lean", "prd-epic-based",
		"architecture-c4-lite", "architecture-arc42",
		"spec-feature", "spec-rfc",
		"reference-cli", "reference-config", "reference-error-catalog",
		"behavior-gherkin",
		"implementation-tech-stack",
	}
	if got := Unported(); !slices.Equal(got, want) {
		t.Fatalf("Unported() = %v, want %v", got, want)
	}
	for _, name := range want {
		if Ported(name) {
			t.Fatalf("Ported(%q) = true", name)
		}
	}
}

func TestPorted_ChecksTheAssetFile(t *testing.T) {
	// A README template is not a page template, but it shows that Ported
	// finds an embedded templates/<name>.md file.
	if !Ported("readme-decisions") {
		t.Fatal("Ported(readme-decisions) = false")
	}
	if got := Asset("spec-rfc"); got != "templates/spec-rfc.md" {
		t.Fatalf("Asset = %q", got)
	}
}
