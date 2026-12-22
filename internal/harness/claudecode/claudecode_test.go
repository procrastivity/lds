package claudecode_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/asset"
	"github.com/procrastivity/lds/internal/buildinfo"
	"github.com/procrastivity/lds/internal/harness/claudecode"
	"github.com/procrastivity/lds/internal/manifest"
)

// guides are the mode guides that the skill's router names (brief,
// decision 6): the skill loads each one with `lds asset guide/<mode>.md`.
var guides = []string{"guide/create.md", "guide/drift.md", "guide/shape.md", "guide/setup.md"}

// TestGuides_ResolveEmbedded pins that each guide ships in the binary and
// resolves through the asset chain with no project or user copy.
func TestGuides_ResolveEmbedded(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, name := range guides {
		got, err := asset.ResolveIn("", name)
		if err != nil {
			t.Fatalf("ResolveIn(%q): %v", name, err)
		}
		if got.Source != asset.SourceEmbedded {
			t.Errorf("%s: source = %s, want embedded", name, got.Source)
		}
		if len(strings.TrimSpace(string(got.Bytes()))) == 0 {
			t.Errorf("%s: empty", name)
		}
	}
}

// TestGenerate_SkillNamesGuides pins the router: the projected SKILL.md
// tells the agent how to load each guide.
func TestGenerate_SkillNamesGuides(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m, err := manifest.Build(&cobra.Command{Use: "lds"}, buildinfo.Info{Version: "v0.0.0-test"})
	if err != nil {
		t.Fatalf("manifest.Build: %v", err)
	}
	files, err := claudecode.Generate(m)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	skill := string(files["SKILL.md"])
	for _, name := range guides {
		if want := "lds asset " + name; !strings.Contains(skill, want) {
			t.Errorf("SKILL.md does not name %q:\n%s", want, skill)
		}
	}
}
