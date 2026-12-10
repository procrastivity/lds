package check

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// editConfig replaces from with to in the config of the fixture at root.
func editConfig(t *testing.T, root, from, to string) {
	t.Helper()
	cfg := filepath.Join(root, ".lds", "config.yaml")
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(data), from, to, 1)
	if out == string(data) {
		t.Fatal("config edit changed nothing")
	}
	if err := os.WriteFile(cfg, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// featureFindings are the findings of the features fixture, with its
// behaviors folder at dir. A .feature file in a subfolder or in another
// layer folder is not scanned, a plain comment is not guidance, and a
// link in a comment is not checked.
func featureFindings(dir string) []findingKey {
	login := dir + "/login.feature"
	return []findingKey{
		{login, 3, Error, codeContentGuidance},
		{login, 4, Error, codeContentGuidance},
		{login, 6, Error, codeContentPlaceholder},
		{login, 7, Advisory, codeContentTODO},
		{dir + "/unlinked.feature", 0, Error, codeIndexPageUnlinked},
	}
}

func TestFeatures_Fixture(t *testing.T) {
	r := runFixture(t, "features", nil)
	if got, want := findingKeys(r), featureFindings("engineering/behaviors"); !reflect.DeepEqual(got, want) {
		t.Fatalf("findings =\n%+v\nwant\n%+v\nall: %+v", got, want, r.Findings)
	}
}

func TestFeatures_Messages(t *testing.T) {
	msgs := map[string]string{}
	for _, f := range runFixture(t, "features", nil).Findings {
		msgs[f.Code] = f.Message
	}
	want := map[string]string{
		codeContentGuidance:    "template guidance comment # lds: … is still in the page",
		codeContentPlaceholder: "unfilled template placeholder {{ persona }}",
		codeContentTODO:        "TODO: stub; fill it when the fact is known",
		codeIndexPageUnlinked:  "page is not linked from engineering/behaviors/README.md",
	}
	if !reflect.DeepEqual(msgs, want) {
		t.Fatalf("messages = %q, want %q", msgs, want)
	}
}

// TestFeatures_Fragment checks that a fragment on a link to a .feature
// page is not checked, as before.
func TestFeatures_Fragment(t *testing.T) {
	r := runFixture(t, "features", nil)
	want := Skipped{Path: "engineering/behaviors/README.md", Line: 4, Code: skipLinkFragmentUnchecked, Reason: "fragments are checked only on Markdown files"}
	for _, s := range r.Skipped {
		if s == want {
			return
		}
	}
	t.Fatalf("skips = %+v, want %+v", r.Skipped, want)
}

// TestFeatures_Skipped checks that no .feature file is scanned when the
// behaviors layer is set to skip.
func TestFeatures_Skipped(t *testing.T) {
	r := runFixture(t, "features", func(root string) {
		editConfig(t, root, "{template: behavior-gherkin}", "skip")
	})
	want := []findingKey{{"engineering/behaviors", 0, Advisory, codeLayoutSkippedLayer}}
	if got := findingKeys(r); !reflect.DeepEqual(got, want) {
		t.Fatalf("findings = %+v, want %+v", got, want)
	}
}

// TestFeatures_Moved checks a behaviors folder that the config moves
// outside the engineering track.
func TestFeatures_Moved(t *testing.T) {
	r := runFixture(t, "features", func(root string) {
		editConfig(t, root, "{template: behavior-gherkin}", "{template: behavior-gherkin, path: features}")
		if err := os.Rename(filepath.Join(root, "engineering", "behaviors"), filepath.Join(root, "features")); err != nil {
			t.Fatal(err)
		}
		readme := "# Engineering\n\n- [Behaviors](../features/README.md)\n"
		if err := os.WriteFile(filepath.Join(root, "engineering", "README.md"), []byte(readme), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if got, want := findingKeys(r), featureFindings("features"); !reflect.DeepEqual(got, want) {
		t.Fatalf("findings =\n%+v\nwant\n%+v", got, want)
	}
}

// TestFeatures_ReadmeMissing checks that .feature files are content for
// the index.readme-missing advisory.
func TestFeatures_ReadmeMissing(t *testing.T) {
	r := runFixture(t, "features", func(root string) {
		dir := filepath.Join(root, "engineering", "behaviors")
		if err := os.Remove(filepath.Join(dir, "README.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(dir, "nested")); err != nil {
			t.Fatal(err)
		}
	})
	for _, f := range r.Findings {
		if f.Code == codeIndexReadmeMissing && f.Path == "engineering/behaviors" {
			return
		}
	}
	t.Fatalf("findings = %+v, want %s for engineering/behaviors", r.Findings, codeIndexReadmeMissing)
}

// TestFeatures_ScanSafety checks that a symlinked .feature file and one
// that is not UTF-8 are skipped and recorded, as a Markdown page is.
func TestFeatures_ScanSafety(t *testing.T) {
	r := runFixture(t, "features", func(root string) {
		dir := filepath.Join(root, "engineering", "behaviors")
		if err := os.Symlink("login.feature", filepath.Join(dir, "link.feature")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bad.feature"), []byte("# lds: \xff\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	skips := map[string]string{}
	for _, s := range r.Skipped {
		skips[s.Path] = s.Code
	}
	if skips["engineering/behaviors/link.feature"] != skipScanSymlink || skips["engineering/behaviors/bad.feature"] != skipScanInvalidUTF8 {
		t.Fatalf("skips = %+v, want scan.symlink and scan.invalid-utf8", r.Skipped)
	}
	for _, f := range r.Findings {
		if f.Path == "engineering/behaviors/link.feature" || (f.Path == "engineering/behaviors/bad.feature" && f.Code != codeIndexPageUnlinked) {
			t.Fatalf("finding %+v on a skipped .feature file", f)
		}
	}
}
