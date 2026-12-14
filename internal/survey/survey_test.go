package survey

import (
	"strings"
	"testing"
)

const hash = "0000000000000000000000000000000000000000000000000000000000000000"

func TestClassify(t *testing.T) {
	cases := []struct {
		path string
		f    Facts
		want string
	}{
		{"engineering/README.md", Facts{LDSPage: true, Cited: true}, KindLDSPage},
		{".github/PULL.md", Facts{}, KindToolState},
		{".wip/x/y.md", Facts{Cited: true}, KindToolState},
		{"vendor/x/README.md", Facts{FolderHasCode: true}, KindVendored},
		{"node_modules/x/a.md", Facts{}, KindVendored},
		{"internal/x/testdata/a.md", Facts{}, KindFixture},
		{"fixtures/a.md", Facts{}, KindFixture},
		{"web/__fixtures__/a/b.md", Facts{}, KindFixture},
		{"internal/x/testdata/a.md", Facts{Cited: true}, KindFixture},
		{"testdata/README.md", Facts{FolderHasCode: true}, KindFixture},
		{"testdata/LICENSE.md", Facts{}, KindFixture},
		{".github/testdata/a.md", Facts{}, KindToolState},
		{"vendor/testdata/a.md", Facts{}, KindVendored},
		{"internal/x/testdatax/a.md", Facts{}, KindDoc},
		{"docs/fixture/a.md", Facts{}, KindDoc},
		{"LICENSE.md", Facts{}, KindLegal},
		{"docs/NOTICE.md", Facts{Cited: true}, KindLegal},
		{"third-party/a.md", Facts{}, KindLegal},
		{"docs/tooling.md", Facts{Cited: true}, KindCited},
		{"README.md", Facts{}, KindRootReadme},
		{"README.md", Facts{Cited: true}, KindCited},
		{"cmd/README.md", Facts{FolderHasCode: true}, KindLocalReadme},
		{"docs/README.md", Facts{}, KindDoc},
		{"docs/notes.md", Facts{}, KindDoc},
	}
	for _, c := range cases {
		if got := Classify(c.path, c.f); got != c.want {
			t.Errorf("Classify(%q, %+v) = %s, want %s", c.path, c.f, got, c.want)
		}
	}
}

func TestNeedsDispositionFixture(t *testing.T) {
	if NeedsDisposition(KindFixture) {
		t.Error("a fixture must not wait for a disposition")
	}
}

func TestParseRoundTrip(t *testing.T) {
	st := &State{Version: 1, Head: "abc", Files: map[string]Item{
		"docs/a.md": {SHA256: hash, Lines: 3, Kind: KindCited, CitedBy: []string{"Makefile:12"}, Disposition: DispMoveOther, Track: TrackEngineering, Note: "x"},
		"b.md":      {SHA256: hash, Lines: 0, Kind: KindDoc, Changed: true},
	}}
	data, err := st.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("m.yaml", data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if err := got.Validate("m.yaml", false); err != nil {
		t.Fatal(err)
	}
	if got.Files["docs/a.md"].CitedBy[0] != "Makefile:12" || !got.Files["b.md"].Changed {
		t.Fatalf("round trip lost fields:\n%s", data)
	}
}

func TestParseAndValidateRefuse(t *testing.T) {
	head := "version: 1\nhead: x\ndirty: false\nfiles:\n"
	entry := func(extra string) string {
		return head + "  a.md:\n    sha256: \"" + hash + "\"\n    lines: 1\n    kind: doc\n" + extra
	}
	cases := []struct {
		name, data, want string
		user             bool
	}{
		{"not yaml", "a: [", "", false},
		{"missing key", "version: 1\nhead: x\n", "is required", false},
		{"version", strings.Replace(entry(""), "version: 1", "version: 2", 1), "version must be 1", false},
		{"unknown field", entry("    bogus: 1\n"), "bogus", false},
		{"bad path", strings.Replace(entry(""), "  a.md:", "  ../a.md:", 1), "no ..", false},
		{"bad hash", strings.Replace(entry(""), hash, "zz", 1), "sha256", false},
		{"bad kind", strings.Replace(entry(""), "kind: doc", "kind: nope", 1), "kind must", false},
		{"bad disposition", entry("    disposition: keep\n"), "disposition must", false},
		{"move without track", entry("    disposition: move-other\n"), "track is required", false},
		{"track without move", entry("    disposition: stay\n    track: user\n"), "only for move-other", false},
		{"user track missing", entry("    disposition: move-other\n    track: user\n"), "needs a user track", false},
	}
	for _, c := range cases {
		st, err := Parse("m.yaml", []byte(c.data))
		if err == nil {
			err = st.Validate("m.yaml", c.user)
		}
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "m.yaml") {
			t.Errorf("%s: error %q lacks %q", c.name, err, c.want)
		}
	}
}

func TestParseErrorDoesNotOfferFresh(t *testing.T) {
	data := "version: 1\nhead: x\ndirty: false\nfiles:\n  a.md:\n    note: a: b\n"
	_, err := Parse("m.yaml", []byte(data))
	if err == nil {
		t.Fatal("no error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "Quote a note") {
		t.Errorf("no quoting hint: %q", msg)
	}
	if strings.Contains(msg, "or run lds survey --fresh") {
		t.Errorf("offers --fresh: %q", msg)
	}
}
