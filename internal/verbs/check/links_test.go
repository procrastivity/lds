package check

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// runFixture copies testdata/<name> to a temp dir, lets prepare change it,
// and runs check on the copy.
func runFixture(t *testing.T, name string, prepare func(root string)) *Report {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", name))); err != nil {
		t.Fatal(err)
	}
	if prepare != nil {
		prepare(root)
	}
	proj, err := project.Open(root, root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLinks_Fixture(t *testing.T) {
	r := runFixture(t, "links", nil)

	type key struct {
		path string
		line int
		code string
	}
	var findings []key
	for _, f := range r.Findings {
		if f.Severity != Error {
			t.Errorf("finding %+v: severity %q, want error", f, f.Severity)
		}
		findings = append(findings, key{f.Path, f.Line, f.Code})
	}
	vision := "engineering/product/vision.md"
	wantFindings := []key{
		{vision, 5, codeLinkAnchorMissing},
		{vision, 5, codeLinkAnchorMissing},
		{vision, 5, codeLinkBroken},
		{vision, 6, codeLinkUndefinedRef},
	}
	if !reflect.DeepEqual(findings, wantFindings) {
		t.Fatalf("findings =\n%+v\nwant\n%+v\nall: %+v", findings, wantFindings, r.Findings)
	}

	var skips []key
	for _, s := range r.Skipped {
		skips = append(skips, key{s.Path, s.Line, s.Code})
	}
	wantSkips := []key{
		{"README.md", 5, skipLinkExternal},
		{vision, 15, skipLinkAbsolute},
		{vision, 15, skipLinkOutsideRoot},
		{vision, 15, skipLinkQuery},
		{vision, 16, "link.image"},
		{vision, 16, skipLinkLineFragment},
		{vision, 16, "link.shortcut-reference"},
		{vision, 16, "link.unsupported"},
		{vision, 17, "link.autolink"},
		{vision, 17, skipLinkFragmentUnchecked},
		{vision, 17, skipLinkFragmentUnchecked},
		{vision, 17, "link.html"},
		{vision, 18, skipLinkAnchorsUnknown},
	}
	if !reflect.DeepEqual(skips, wantSkips) {
		t.Fatalf("skips =\n%+v\nwant\n%+v", skips, wantSkips)
	}
	if r.Summary.Errors != 4 || r.Summary.Advisories != 0 {
		t.Fatalf("summary = %+v", r.Summary)
	}
}

func TestLinks_Symlinks(t *testing.T) {
	r := runFixture(t, "links", func(root string) {
		product := filepath.Join(root, "engineering", "product")
		if err := os.Symlink("vision.md", filepath.Join(product, "alias.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(product, filepath.Join(root, "engineering", "linked")); err != nil {
			t.Fatal(err)
		}
		page := "# Page\n[alias](alias.md) [through](../linked/vision.md)\n"
		if err := os.WriteFile(filepath.Join(product, "page.md"), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	got := map[string][]string{}
	for _, s := range r.Skipped {
		got[s.Path] = append(got[s.Path], s.Code)
	}
	want := map[string][]string{
		"engineering/linked":           {skipScanSymlink},
		"engineering/product/alias.md": {skipScanSymlink},
		"engineering/product/page.md":  {skipLinkSymlink, skipLinkSymlink},
	}
	for path, codes := range want {
		if !reflect.DeepEqual(got[path], codes) {
			t.Errorf("skips for %s = %v, want %v", path, got[path], codes)
		}
	}
	for _, f := range r.Findings {
		if !strings.HasPrefix(f.Code, "link.") {
			continue // the index rule reports page.md, which the product README does not link
		}
		if f.Path == "engineering/product/page.md" || f.Path == "engineering/product/alias.md" {
			t.Errorf("unexpected finding %+v", f)
		}
	}
}

func TestLinks_UnreadablePages(t *testing.T) {
	r := runFixture(t, "links", func(root string) {
		dir := filepath.Join(root, "engineering", "product")
		big := make([]byte, maxPageBytes+1)
		for i := range big {
			big[i] = 'x'
		}
		if err := os.WriteFile(filepath.Join(dir, "big.md"), big, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bad.md"), []byte("# Bad\n\xff\n[x](nope.md)\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	got := map[string]string{}
	for _, s := range r.Skipped {
		got[s.Path] = s.Code
	}
	if got["engineering/product/big.md"] != skipScanTooLarge || got["engineering/product/bad.md"] != skipScanInvalidUTF8 {
		t.Fatalf("skips = %+v", r.Skipped)
	}
}

func TestScanRoots(t *testing.T) {
	cfg := &project.Config{
		Tracks: project.Tracks{Engineering: "engineering", User: "docs"},
		Layers: []project.Layer{
			{Name: "behaviors", Path: "features"},
			{Name: "specs", Path: "engineering/specs-moved"},
			{Name: "reference", Skip: true, Path: "skipped"},
		},
	}
	if got, want := scanRoots(cfg), []string{"docs", "engineering", "features"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("scanRoots = %v, want %v", got, want)
	}
}

// TestLocalLinks checks the links that lds shape close reads: the pages
// that check scans, in path order, with the local targets and no
// fragment. A page outside the tracks gives no link.
func TestLocalLinks(t *testing.T) {
	proj, err := project.Open(filepath.Join("testdata", "links"), filepath.Join("testdata", "links"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := safefs.New(proj.Root)
	if err != nil {
		t.Fatal(err)
	}
	links, err := LocalLinks(root, proj.Config)
	if err != nil {
		t.Fatal(err)
	}
	want := []LocalLink{
		{"README.md", 3, "engineering"},
		{"README.md", 3, "engineering/decisions/0001-use-lds.md"},
		{"README.md", 4, "evidence/notes.md"},
	}
	if len(links) < len(want) || !reflect.DeepEqual(links[:len(want)], want) {
		t.Fatalf("links = %+v", links)
	}
	pages := map[string]bool{}
	for _, l := range links {
		pages[l.Page] = true
		if strings.Contains(l.Target, "#") {
			t.Errorf("link %+v keeps its fragment", l)
		}
	}
	if pages["evidence/notes.md"] || !pages["engineering/product/vision.md"] {
		t.Fatalf("pages = %v", pages)
	}
	if !slices.Contains(links, LocalLink{"engineering/product/vision.md", 5, "engineering/product/nope.md"}) {
		t.Fatal("the broken link of vision.md is not listed")
	}
}
