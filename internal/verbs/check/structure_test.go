package check

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type findingKey struct {
	Path     string
	Line     int
	Severity Severity
	Code     string
}

func findingKeys(r *Report) []findingKey {
	keys := []findingKey{}
	for _, f := range r.Findings {
		keys = append(keys, findingKey{f.Path, f.Line, f.Severity, f.Code})
	}
	return keys
}

func TestStructure_Fixtures(t *testing.T) {
	adr := "engineering/decisions/"
	arch := "engineering/architecture/appendices/"
	tests := []struct {
		fixture string
		want    []findingKey
	}{
		{"clean", []findingKey{}},
		{"structure-layout", []findingKey{
			{"engineering/behaviors", 0, Advisory, codeLayoutSkippedLayer},
			{"engineering/decisions", 0, Error, codeIndexFolderUnlinked},
			{"engineering/maintenance/audit.md", 0, Error, codeMaintenanceCopy},
			{"engineering/maintenance/refine.md", 0, Error, codeMaintenanceCopy},
			{"engineering/maintenance/sync.md", 0, Error, codeMaintenanceCopy},
			{"engineering/maintenance/update.md", 0, Error, codeMaintenanceCopy},
			{"engineering/notes", 0, Error, codeLayoutUnknownFolder},
			// A page in the engineering root breaks the layout rule, and the
			// engineering README does not index it.
			{"engineering/stray.md", 0, Error, codeIndexPageUnlinked},
			{"engineering/stray.md", 0, Error, codeLayoutUnknownFolder},
		}},
		{"structure-moved", []findingKey{
			{"engineering/specs", 0, Error, codeLayoutUnknownFolder},
			{"specs-root", 0, Error, codeIndexFolderUnlinked},
			{"specs-root/logout.md", 0, Error, codeIndexPageUnlinked},
		}},
		{"structure-adr", []findingKey{
			{adr + "0001-second.md", 0, Error, codeADRDuplicateNumber},
			{adr + "0004-gap.md", 0, Advisory, codeADRNumberGap},
			{adr + "0004-gap.md", 0, Advisory, codeADRNumberGap},
			{adr + "0005-no-status.md", 0, Error, codeADRStatusMissing},
			{adr + "0006-draft.md", 3, Error, codeADRStatusUnknown},
			{adr + "0008-superseded-no-link.md", 3, Error, codeADRStatusUnknown},
			{adr + "0010-status-in-code.md", 0, Error, codeADRStatusMissing},
			{adr + "Bad_Name.md", 0, Error, codeADRBadName},
			{adr + "appendices", 0, Error, codeADRAppendix},
		}},
		{"structure-appendix", []findingKey{
			{arch + "ghost/orphan.md", 0, Error, codeAppendixParentMissing},
			{arch + "loose.md", 0, Error, codeAppendixParentMissing},
			{arch + "overview/in-code.md", 0, Error, codeAppendixUnlinked},
			{arch + "overview/unlinked.md", 0, Error, codeAppendixUnlinked},
		}},
		{"structure-index", []findingKey{
			{"docs/guides", 0, Advisory, codeIndexReadmeMissing},
			{"docs/install.md", 0, Error, codeIndexPageUnlinked},
			{"engineering/implementation", 0, Advisory, codeIndexReadmeMissing},
			{"engineering/product/roadmap.md", 0, Error, codeIndexPageUnlinked},
			{"engineering/specs", 0, Advisory, codeIndexReadmeMissing},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			r := runFixture(t, tt.fixture, nil)
			if got := findingKeys(r); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("findings =\n%+v\nwant\n%+v\nall: %+v", got, tt.want, r.Findings)
			}
		})
	}
}

func TestStructure_ADRGapNumbers(t *testing.T) {
	r := runFixture(t, "structure-adr", nil)
	var msgs []string
	for _, f := range r.Findings {
		if f.Code == codeADRNumberGap {
			msgs = append(msgs, f.Message)
		}
	}
	want := []string{
		"ADR number 0002 is missing before this ADR",
		"ADR number 0003 is missing before this ADR",
	}
	if !reflect.DeepEqual(msgs, want) {
		t.Fatalf("gap messages = %q, want %q", msgs, want)
	}
}

func TestStructure_MovedLayerFolderLinks(t *testing.T) {
	for _, target := range []string{"../specs-root/", "../specs-root/README.md"} {
		t.Run(target, func(t *testing.T) {
			r := runFixture(t, "structure-moved", func(root string) {
				data := "# Engineering\n\n[Specs](" + target + ")\n"
				if err := os.WriteFile(filepath.Join(root, "engineering", "README.md"), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			})
			for _, f := range r.Findings {
				if f.Code == codeIndexFolderUnlinked {
					t.Fatalf("linked moved layer: %+v", f)
				}
			}
		})
	}
}

func TestStructure_EmptyUserTypes(t *testing.T) {
	r := runFixture(t, "clean", func(root string) {
		if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "docs", "README.md"), []byte("# Docs\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{"getting-started", "guides", "reference", "explanation"} {
			folder := filepath.Join(root, "docs", dir)
			if err := os.MkdirAll(folder, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(folder, "README.md"), []byte("# Index\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	for _, f := range r.Findings {
		if strings.HasPrefix(f.Code, "index.") {
			t.Fatalf("empty user folder: %+v", f)
		}
	}
}

func TestStructure_ADRStatusValues(t *testing.T) {
	tests := []struct {
		line string
		ok   bool
	}{
		{"accepted", true},
		{"Proposed", true},
		{"REJECTED", true},
		{"deprecated", true},
		{"Superseded by [ADR-0002](0002-x.md)", true},
		{"superseded by [ADR-0002][adr2]", true},
		{"superseded by [ADR-0002](0002-x.md) on 2026-12-09", true},
		{"superseded by 0002", false},
		{"accepted, mostly", false},
		{"draft", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := adrStatusValue.MatchString(tt.line); got != tt.ok {
			t.Errorf("status %q: match = %v, want %v", tt.line, got, tt.ok)
		}
	}
}

// TestStructure_Symlinks checks that a symlinked folder under the
// engineering root is skipped by the scan, and is never a layout finding.
func TestStructure_Symlinks(t *testing.T) {
	r := runFixture(t, "clean", func(root string) {
		if err := os.Symlink(filepath.Join(root, "engineering", "decisions"), filepath.Join(root, "engineering", "elsewhere")); err != nil {
			t.Fatal(err)
		}
	})
	if got := findingKeys(r); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
	found := false
	for _, s := range r.Skipped {
		if s.Path == "engineering/elsewhere" && s.Code == skipScanSymlink {
			found = true
		}
	}
	if !found {
		t.Fatalf("skips = %+v, want scan.symlink for engineering/elsewhere", r.Skipped)
	}
}

// TestStructure_OtherFolders checks that both other/ folders are known
// folders, and that no layer or template rule applies to a page in them
// (ADR-0007).
func TestStructure_OtherFolders(t *testing.T) {
	page := "# Handoff\n\n{{unfilled}}\n\n<!-- lds: guidance -->\n\nTODO: fill in.\n\n[gone](missing.md)\n"
	r := runFixture(t, "clean", func(root string) {
		for rel, data := range map[string]string{
			"engineering/other/release/HANDOFF.md": page,
			"docs/other/handoffs/2026-11.md":       page,
			"docs/README.md":                       "# Docs\n",
			"docs/other/README.md":                 "# Other\n\n[gone](missing.md)\n",
		} {
			full := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	for _, f := range r.Findings {
		if f.Code == codeLayoutUnknownFolder || strings.HasPrefix(f.Code, "content.") || strings.HasPrefix(f.Code, "size.") {
			t.Fatalf("other/ page got a layer or template finding: %+v", f)
		}
	}
	// A broken link in a moved page is advisory. In the index that lds
	// writes, it is an error.
	want := map[string]Severity{
		"engineering/other/release/HANDOFF.md": Advisory,
		"docs/other/handoffs/2026-11.md":       Advisory,
		"docs/other/README.md":                 Error,
	}
	for _, f := range r.Findings {
		if f.Code == codeLinkBroken {
			if want[f.Path] != f.Severity {
				t.Errorf("%s: link.broken is %s, want %s", f.Path, f.Severity, want[f.Path])
			}
			delete(want, f.Path)
		}
	}
	if len(want) != 0 {
		t.Fatalf("no link.broken finding for %v", want)
	}
}

// TestStructure_UserUnsorted checks the advisory finding for Markdown in
// the user track outside the type folders and other/. It names lds survey.
func TestStructure_UserUnsorted(t *testing.T) {
	r := runFixture(t, "clean", func(root string) {
		for rel, data := range map[string]string{
			"docs/README.md":              "# Docs\n",
			"docs/handoffs/2026-11.md":    "# Handoff\n",
			"docs/handoffs/deep/x.md":     "# X\n",
			"docs/images/logo.png":        "x",
			"docs/guides/README.md":       "# Guides\n",
			"docs/other/old/README.md":    "# Old\n",
			"docs/.hidden/secret.md":      "# Hidden\n",
			"docs/getting-started/a/b.md": "# B\n",
		} {
			full := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	var got []Finding
	for _, f := range r.Findings {
		if f.Code == codeLayoutUserUnsorted {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].Path != "docs/handoffs" || got[0].Severity != Advisory ||
		!strings.Contains(got[0].Message, "2 Markdown file(s)") || !strings.Contains(got[0].Message, "lds survey") {
		t.Fatalf("findings = %+v, want one advisory for docs/handoffs that names lds survey", got)
	}
}

// TestStructure_UserRootFile checks that a Markdown file directly in the
// user track root gets one finding: index.page-unlinked when the README
// does not link it, layout.user-unsorted when it does.
func TestStructure_UserRootFile(t *testing.T) {
	for _, linked := range []bool{false, true} {
		r := runFixture(t, "clean", func(root string) {
			readme := "# Docs\n"
			if linked {
				readme += "\n[Install](install.md)\n"
			}
			for rel, data := range map[string]string{"docs/README.md": readme, "docs/install.md": "# Install\n"} {
				full := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		})
		var codes []string
		for _, f := range r.Findings {
			if f.Path == "docs/install.md" {
				codes = append(codes, f.Code)
			}
		}
		want := codeIndexPageUnlinked
		if linked {
			want = codeLayoutUserUnsorted
		}
		if len(codes) != 1 || codes[0] != want {
			t.Fatalf("linked=%v: findings %v, want only %s", linked, codes, want)
		}
	}
}

// TestStructure_EmptyFolder checks that a folder with no file, such as the
// one that lds shape close leaves, is not an unknown folder. A folder that
// holds a file below it still is.
func TestStructure_EmptyFolder(t *testing.T) {
	r := runFixture(t, "clean", func(root string) {
		for _, dir := range []string{"engineering/emptied/deeper", "engineering/holds/deeper"} {
			if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(root, "engineering/holds/deeper/x.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	got := map[string]bool{}
	for _, f := range r.Findings {
		if f.Code == codeLayoutUnknownFolder {
			got[f.Path] = true
		}
	}
	if got["engineering/emptied"] || !got["engineering/holds"] {
		t.Fatalf("unknown-folder findings = %v", got)
	}
}

func TestStructure_OtherIndexes(t *testing.T) {
	for _, track := range []string{"engineering", "docs"} {
		for _, tt := range []struct {
			name     string
			page     string
			readme   bool
			link     string
			missing  bool
			unlinked bool
		}{
			{name: "absent"},
			{name: "empty"},
			{name: "empty nested folders"},
			{name: "index only", readme: true},
			{name: "asset only", page: "image.png"},
			{name: "hidden page", page: ".hidden/note.md"},
			{name: "direct page", page: "note.md", missing: true, unlinked: true},
			{name: "nested page", page: "handoffs/deep/note.MD", missing: true, unlinked: true},
			{name: "nested README", page: "handoffs/README.md", missing: true, unlinked: true},
			{name: "index without track link", page: "note.md", readme: true, unlinked: true},
			{name: "folder link without index", page: "note.md", link: "other/", missing: true},
			{name: "correct folder index", page: "note.md", readme: true, link: "./other/"},
			{name: "correct README index", page: "handoffs/note.md", readme: true, link: "other/README.md"},
			{name: "reference link", page: "note.md", readme: true, link: "reference"},
			{name: "code is not a link", page: "note.md", readme: true, link: "code", unlinked: true},
		} {
			t.Run(track+"/"+tt.name, func(t *testing.T) {
				r := runFixture(t, "clean", func(root string) {
					write := func(rel, data string) {
						t.Helper()
						full := filepath.Join(root, filepath.FromSlash(rel))
						if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
							t.Fatal(err)
						}
					}
					// Keep the clean fixture's layer links in the engineering track.
					readme := "# Track\n"
					if track == "engineering" {
						readme += "\n[Decisions](decisions/README.md)\n"
					}
					switch tt.link {
					case "":
					case "reference":
						readme += "\n[Other][other]\n\n[other]: other/README.md\n"
					case "code":
						readme += "\n`[Other](other/)`\n"
					default:
						readme += "\n[Other](" + tt.link + ")\n"
					}
					write(track+"/README.md", readme)
					if tt.name != "absent" {
						if err := os.MkdirAll(filepath.Join(root, track, "other", "empty", "deep"), 0o755); err != nil {
							t.Fatal(err)
						}
					}
					if tt.page != "" {
						write(track+"/other/"+tt.page, "# Note\n")
					}
					if tt.readme {
						index := "# Other\n"
						if tt.page != "" {
							index += "\n[Note](" + tt.page + ")\n"
						}
						write(track+"/other/README.md", index)
					}
				})
				want := []findingKey{}
				if tt.unlinked {
					want = append(want, findingKey{track + "/other", 0, Advisory, codeIndexFolderUnlinked})
				}
				if tt.missing {
					want = append(want, findingKey{track + "/other", 0, Advisory, codeIndexReadmeMissing})
				}
				if got := findingKeys(r); !reflect.DeepEqual(got, want) {
					t.Fatalf("findings = %+v, want %+v", got, want)
				}
				if err := findingsError(r); err != nil {
					t.Fatalf("advisory-only check failed: %v", err)
				}
			})
		}
	}
}
