package survey

import (
	"path"
	"strings"
)

// Facts are what Classify needs to know about a file besides its path.
type Facts struct {
	// Cited is true when a tracked file that is not Markdown names the
	// path.
	Cited bool
	// LDSPage is true when .lds/config.yaml exists and the path is a page
	// that lds manages: in a layer folder, a user type folder or an
	// other/ folder, or the README of a track root.
	LDSPage bool
	// FolderHasCode is true when the folder of the path also holds a
	// tracked file that is not Markdown.
	FolderHasCode bool
}

// Classify gives the kind of the Markdown file p, a path from the project
// root with forward slashes. The first kind of the spec's table that
// applies wins.
func Classify(p string, f Facts) string {
	dirs := strings.Split(path.Dir(p), "/")
	if path.Dir(p) == "." {
		dirs = nil
	}
	base := path.Base(p)
	switch {
	case f.LDSPage:
		return KindLDSPage
	case anyDir(dirs, func(d string) bool { return strings.HasPrefix(d, ".") }):
		return KindToolState
	case anyDir(dirs, func(d string) bool { return d == "vendor" || d == "node_modules" }):
		return KindVendored
	case InFixtureFolder(p):
		return KindFixture
	case isLegalName(base) || anyDir(dirs, func(d string) bool { return d == "third-party" }):
		return KindLegal
	case f.Cited:
		return KindCited
	case p == "README.md":
		return KindRootReadme
	case base == "README.md" && f.FolderHasCode:
		return KindLocalReadme
	}
	return KindDoc
}

// InFixtureFolder reports whether a folder in the path p is named
// testdata, fixtures or __fixtures__. A file there is a test fixture and
// does not cite another file.
func InFixtureFolder(p string) bool {
	d := path.Dir(p)
	if d == "." {
		return false
	}
	return anyDir(strings.Split(d, "/"), func(d string) bool {
		return d == "testdata" || d == "fixtures" || d == "__fixtures__"
	})
}

// NeedsDisposition reports whether a file of this kind waits for a
// disposition from the skill. The other kinds have a default: lds manages
// an lds-page, and the table of kinds gives the rest.
func NeedsDisposition(kind string) bool {
	switch kind {
	case KindCited, KindRootReadme, KindDoc:
		return true
	}
	return false
}

func anyDir(dirs []string, f func(string) bool) bool {
	for _, d := range dirs {
		if f(d) {
			return true
		}
	}
	return false
}

func isLegalName(base string) bool {
	for _, pre := range []string{"LICENSE", "NOTICE", "COPYING"} {
		if strings.HasPrefix(base, pre) {
			return true
		}
	}
	return false
}
