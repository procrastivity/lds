package shape

import (
	"reflect"
	"strings"
	"testing"
)

func TestWithSources_New(t *testing.T) {
	for _, tt := range []struct {
		name    string
		sources map[string]Source
		want    string
	}{
		{"no sources", nil, "version: 2\nsources: {}\nroute: \"ID\"\nentries: []\nexcluded: []\n"},
		{
			"sorted by path",
			map[string]Source{
				"z.md":   {SHA256: hexA, Lines: 3},
				"a/b.md": {SHA256: hexB, Lines: 0},
			},
			"version: 2\nsources:\n" +
				"  a/b.md: {sha256: \"" + hexB + "\", lines: 0}\n" +
				"  z.md: {sha256: \"" + hexA + "\", lines: 3}\n" +
				"route: \"ID\"\nentries: []\nexcluded: []\n",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := WithSources(nil, tt.sources)
			if err != nil {
				t.Fatal(err)
			}
			m, err := Parse(File, got)
			if err != nil || m.Route == "" {
				t.Fatalf("new route: %v, %s", err, got)
			}
			if strings.Replace(string(got), m.Route, "ID", 1) != tt.want {
				t.Fatalf("WithSources =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestWithSources_KeepsEntriesAndComments(t *testing.T) {
	in := `# The shape manifest.
version: 1
# Written by lds shape scan.
sources:
  old.md: {sha256: "` + hexA + `", lines: 3}
# Drafted by the skill.
entries:
  # The first entry.
  - id: restart-lds
    from:
      - {file: old.md, lines: 1-2}
    to: engineering/decisions/0002-shape-route.md
    title: The shape route # optional
    confidence: high
    reason: chooses between alternatives
excluded:
  - {file: old.md, lines: 3, reason: "plan steps, done"} # done
`
	sources := map[string]Source{
		"old.md": {SHA256: hexB, Lines: 4},
		"new.md": {SHA256: hexA, Lines: 10},
	}
	out, err := WithSources([]byte(in), sources)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(in,
		`  old.md: {sha256: "`+hexA+`", lines: 3}`,
		`  new.md: {sha256: "`+hexA+`", lines: 10}`+"\n"+`  old.md: {sha256: "`+hexB+`", lines: 4}`, 1)
	if string(out) != want {
		t.Fatalf("WithSources =\n%s\nwant\n%s", out, want)
	}

	before, err := Parse("in", []byte(in))
	if err != nil {
		t.Fatal(err)
	}
	after, err := Parse("out", out)
	if err != nil {
		t.Fatal(err)
	}
	// The new source line moves every later line down by one.
	for i := range after.Entries {
		after.Entries[i].Line--
		for j := range after.Entries[i].From {
			after.Entries[i].From[j].Line--
		}
	}
	for i := range after.Excluded {
		after.Excluded[i].Line--
	}
	if !reflect.DeepEqual(after.Entries, before.Entries) || !reflect.DeepEqual(after.Excluded, before.Excluded) {
		t.Fatalf("entries or excluded changed:\n%+v\n%+v", before, after)
	}
}

func TestWithSources_AddsMissingSources(t *testing.T) {
	// A manifest with no sources key gets one, after version.
	in := "version: 1\nentries: []\n"
	out, err := WithSources([]byte(in), map[string]Source{"a.md": {SHA256: hexA, Lines: 1}})
	if err != nil {
		t.Fatal(err)
	}
	want := "version: 1\nsources:\n  a.md: {sha256: \"" + hexA + "\", lines: 1}\nentries: []\n"
	if string(out) != want {
		t.Fatalf("WithSources =\n%s\nwant\n%s", out, want)
	}
}

func TestWithSources_Refuses(t *testing.T) {
	for _, tt := range []struct {
		name    string
		in      string
		sources map[string]Source
	}{
		{"not YAML", "version: [1\n", nil},
		{"empty file", "", nil},
		{"top level a list", "- 1\n", nil},
		{"an invalid entry", "version: 1\nsources: {}\nentries: [{id: A}]\n", nil},
		{"an invalid hash", "version: 1\nsources: {}\n", map[string]Source{"a.md": {SHA256: "x", Lines: 1}}},
		{"an invalid path", "version: 1\nsources: {}\n", map[string]Source{"../a.md": {SHA256: hexA, Lines: 1}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if out, err := WithSources([]byte(tt.in), tt.sources); err == nil {
				t.Fatalf("WithSources = %q, want an error", out)
			}
		})
	}
}

func TestWithEntries_KeepsOldEntriesAndComments(t *testing.T) {
	data, err := WithSources(nil, map[string]Source{"a.md": {SHA256: hexA, Lines: 3}})
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(string(data), "entries: []", "entries:\n  # kept\n  - id: first\n    from: [{file: a.md, lines: 1}]\n    to: engineering/specs/a.md\n    confidence: low\n    reason: r\n", 1)
	got, err := WithEntries([]byte(old), []Entry{{
		ID:         "second",
		From:       []Span{{File: "a.md", Lines: Range{Start: 2, End: 3}}},
		To:         "docs/other/a.md",
		Confidence: ConfidenceHigh,
		Reason:     "why",
		Aliases:    []string{"D12", "7"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "# kept") {
		t.Errorf("the comment is lost:\n%s", got)
	}
	m, err := Parse(File, got)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Entries) != 2 || m.Entries[1].ID != "second" || m.Entries[1].From[0].Lines != (Range{Start: 2, End: 3}) {
		t.Fatalf("entries = %+v", m.Entries)
	}
	if !reflect.DeepEqual(m.Entries[1].Aliases, []string{"D12", "7"}) {
		t.Errorf("aliases = %v", m.Entries[1].Aliases)
	}
}

func TestParse_Aliases(t *testing.T) {
	doc := func(aliases string) []byte {
		return []byte("version: 1\nsources: {}\nentries:\n  - id: a\n    from: [{file: a.md, lines: 1}]\n    to: x/a.md\n    confidence: high\n    reason: r\n    aliases: " + aliases + "\n")
	}
	m, err := Parse("m.yaml", doc("[D12, 7]"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.Entries[0].Aliases, []string{"D12", "7"}) {
		t.Errorf("aliases = %v", m.Entries[0].Aliases)
	}
	for _, bad := range []string{"[]", "D12", "[\" \"]", "[\"a|b\"]", "[[x]]", "[\" D1\"]"} {
		if _, err := Parse("m.yaml", doc(bad)); err == nil {
			t.Errorf("aliases %s: no error", bad)
		}
	}
}
